package app_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"go-micro.dev/v6/agent"
	. "go-micro.dev/v6/app"
	"go-micro.dev/v6/broker"
	"go-micro.dev/v6/client"
	"go-micro.dev/v6/cmd"
	"go-micro.dev/v6/metadata"
	"go-micro.dev/v6/registry"
	"go-micro.dev/v6/service"
	"go-micro.dev/v6/web"
)

func TestRollback(t *testing.T) {
	var events []string
	reg := registry.NewMemoryRegistry()
	makeService := func(name string) service.Service {
		return service.New(service.Name(name), service.Address("127.0.0.1:0"),
			service.AfterStart(func() error { events = append(events, "start "+name); return nil }),
			service.AfterStop(func() error { events = append(events, "stop "+name); return nil }))
	}
	a := New(Registry(reg), Services(makeService("one"), makeService("two")), Web(http.NewServeMux()), Address("127.0.0.1:notaport"))
	if err := a.Start(); err == nil {
		t.Fatal("expected web startup failure")
	}
	if got := strings.Join(events, ","); got != "start one,start two,stop two,stop one" {
		t.Fatal(got)
	}
	services, err := reg.ListServices()
	if err != nil {
		t.Fatal(err)
	}
	if len(services) != 0 {
		t.Fatalf("services leaked: %v", services)
	}
	if err := a.Stop(); err != nil {
		t.Fatal(err)
	}
	if len(events) != 4 {
		t.Fatal("stopped twice")
	}
}

func TestDefaults(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("ui", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("ui/index.html", []byte("Tasks app"), 0600); err != nil {
		t.Fatal(err)
	}
	svc := service.New(service.Name("identity"), service.Address("127.0.0.1:0"))
	if err := svc.Handle(&Identity{}); err != nil {
		t.Fatal(err)
	}
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || !strings.Contains(string(body), "identity_Identity_Read") {
			t.Errorf("service tool missing from model request: %v", err)
			http.Error(w, "missing service tool", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"Hello from organizer"},"finish_reason":"stop"}]}`))
	}))
	t.Cleanup(model.Close)
	g := agent.New(agent.Name("organizer"), agent.APIKey("test"), agent.BaseURL(model.URL+"/v1"), agent.Model("test"), agent.Provider("openai"))
	restricted := agent.New(agent.Name("restricted"), agent.Services())
	a := New(Services(svc), Agents(g, restricted), Address("127.0.0.1:0"))
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.Stop(); err != nil {
			t.Error(err)
		}
	})
	if got := g.Options().Services; len(got) != 1 || got[0] != "identity" {
		t.Fatalf("default tools: %v", got)
	}
	if got := restricted.Options().Services; got == nil || len(got) != 0 {
		t.Fatalf("explicit tools changed: %v", got)
	}
	for _, tc := range []struct {
		path, body string
		status     int
	}{
		{"/", "", 200},
		{"/api/services/identity/Identity.Read", "{}", 200},
		{"/api/services/identity/Identity.Read", "invalid", 400},
		{"/api/services/external/Identity.Read", "{}", 404},
		{"/api/agents/external", "{}", 404},
		{"/api/agents/organizer", "{}", 400},
		{"/api/agents/organizer", `{"message":"hello"}`, 200},
	} {
		method := http.MethodPost
		if tc.path == "/" {
			method = http.MethodGet
		}
		req, err := http.NewRequest(method, "http://"+a.Options().Address+tc.path, strings.NewReader(tc.body))
		if err != nil {
			t.Fatal(err)
		}
		rsp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(rsp.Body)
		rsp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if rsp.StatusCode != tc.status {
			t.Fatalf("%s: %d %s", tc.path, rsp.StatusCode, body)
		}
		if tc.status == 200 && tc.path == "/api/agents/organizer" && !strings.Contains(string(body), "Hello from organizer") {
			t.Fatalf("agent response: %s", body)
		}
		if tc.path == "/" && string(body) != "Tasks app" {
			t.Fatalf("static assets: %s", body)
		}
		if tc.status == 200 && strings.HasPrefix(tc.path, "/api/services/") && !strings.Contains(string(body), `"user"`) {
			t.Fatalf("service response: %s", body)
		}
	}
	req, err := http.NewRequest(http.MethodPost, "http://"+a.Options().Address+"/api/services/identity/Identity.Read", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rsp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	rsp.Body.Close()
	if rsp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-site write: %d", rsp.StatusCode)
	}
}

func TestCustomWebReplacesDefaults(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /custom", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("custom")) })
	a := New(Web(mux), Address("127.0.0.1:0"))
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.Stop(); err != nil {
			t.Error(err)
		}
	})
	for path, status := range map[string]int{"/custom": 200, "/": 404, "/api/agents/organizer": 404} {
		rsp, err := http.Get("http://" + a.Options().Address + path)
		if err != nil {
			t.Fatal(err)
		}
		rsp.Body.Close()
		if rsp.StatusCode != status {
			t.Fatalf("%s: %d", path, rsp.StatusCode)
		}
	}
}

func TestRunContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a := New(Context(ctx))
	if err := a.Run(); err != nil {
		t.Fatal(err)
	}
	if err := a.Start(); err == nil {
		t.Fatal("restarted stopped app")
	}
}

type IdentityRequest struct{}
type IdentityResponse struct {
	User string `json:"user"`
}
type Identity struct{}

func (*Identity) Read(ctx context.Context, _ *IdentityRequest, rsp *IdentityResponse) error {
	rsp.User, _ = metadata.Get(ctx, "user")
	return nil
}

func TestBrowserContextReachesService(t *testing.T) {
	svc := service.New(service.Name("identity"), service.Address("127.0.0.1:0"))
	if err := svc.Handle(&Identity{}); err != nil {
		t.Fatal(err)
	}
	a := New(Services(svc))
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	defer a.Stop()
	req := httptest.NewRequest(http.MethodGet, "/identity", nil)
	req = req.WithContext(metadata.Set(req.Context(), "user", "alice"))
	rsp := httptest.NewRecorder()
	web.Call[IdentityRequest, IdentityResponse](svc.Client(), "identity", "Identity.Read").ServeHTTP(rsp, req)
	if rsp.Code != 200 || !strings.Contains(rsp.Body.String(), "alice") {
		t.Fatalf("identity lost: %d %s", rsp.Code, rsp.Body.String())
	}
}

type contextAgent struct{ agent.Agent }

func (contextAgent) Name() string { return "identity" }
func (contextAgent) Ask(ctx context.Context, _ string) (*agent.Response, error) {
	user, _ := metadata.Get(ctx, "user")
	if user == "" {
		return nil, errors.New("identity missing")
	}
	return &agent.Response{Reply: user}, nil
}
func TestBrowserContextReachesAgent(t *testing.T) {

	req := httptest.NewRequest(http.MethodPost, "/chat", strings.NewReader(`{"message":"hello"}`))
	req = req.WithContext(metadata.Set(req.Context(), "user", "alice"))
	rsp := httptest.NewRecorder()
	web.Chat(contextAgent{}).ServeHTTP(rsp, req)
	if rsp.Code != 200 || !strings.Contains(rsp.Body.String(), "alice") {
		t.Fatalf("identity lost: %d %s", rsp.Code, rsp.Body.String())
	}
}

func TestStopDrainsBeforeStoppingServices(t *testing.T) {
	svc := service.New(service.Name("drain"), service.Address("127.0.0.1:0"))
	entered, release, shutdown := make(chan struct{}), make(chan struct{}), make(chan struct{})
	a := New(Services(svc), Address("127.0.0.1:0"))
	a.Init(Web(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/probe" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		close(entered)
		<-release
		if _, err := a.Options().Registry.GetService("drain"); err != nil {
			t.Error("service stopped before request finished")
		}
		w.WriteHeader(http.StatusNoContent)
	})))
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		probe := &http.Client{Timeout: 50 * time.Millisecond}
		for {
			rsp, err := probe.Get("http://" + a.Options().Address + "/probe")
			if err != nil {
				close(shutdown)
				return
			}
			_ = rsp.Body.Close()
			time.Sleep(time.Millisecond)
		}
	}()
	result := make(chan error, 1)
	go func() {
		rsp, err := http.Get("http://" + a.Options().Address)
		if err == nil {
			rsp.Body.Close()
		}
		result <- err
	}()
	<-entered
	stopped := make(chan error, 1)
	go func() { stopped <- a.Stop() }()
	<-shutdown
	close(release)
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
}

func (contextAgent) StreamAsk(context.Context, string) (agent.ClientStream, error) {
	return nil, errors.New("not used")
}

func TestResourcesConfigureServiceWithoutCLI(t *testing.T) {
	command := &countingCmd{Cmd: cmd.NewCmd()}
	svc := service.New(service.Name("configured"), service.Address("127.0.0.1:0"), service.Cmd(command))
	reg := registry.NewMemoryRegistry()
	b := broker.NewMemoryBroker()
	a := New(Services(svc), Registry(reg), Broker(b))
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	defer a.Stop()
	if command.calls != 0 {
		t.Fatal("app initialized the CLI")
	}
	if svc.Options().Registry != reg || svc.Server().Options().Registry != reg || svc.Client().Options().Registry != reg {
		t.Fatal("inconsistent service registry")
	}
	shared := svc.Options().Broker
	if a.Options().Broker != b || shared == nil || svc.Server().Options().Broker != shared || svc.Client().Options().Broker != shared {
		t.Fatal("inconsistent service broker")
	}
}

type countingCmd struct {
	cmd.Cmd
	calls int
}

func (c *countingCmd) Init(opts ...cmd.Option) error { c.calls++; return c.Cmd.Init(opts...) }

func TestStopUnblocksRun(t *testing.T) {
	started := make(chan struct{})
	svc := service.New(service.Name("run-stop"), service.Address("127.0.0.1:0"), service.AfterStart(func() error { close(started); return nil }))
	a := New(Services(svc))
	done := make(chan error, 1)
	go func() { done <- a.Run() }()
	<-started
	if err := a.Stop(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run ignored Stop")
	}
}

func TestStartupHookCanReadOptions(t *testing.T) {
	var a App
	svc := service.New(service.Name("hooks"), service.Address("127.0.0.1:0"), service.BeforeStart(func() error {
		if a.Options().Name != "hooks" {
			return errors.New("incorrect app name")
		}
		return nil
	}))
	a = New(Name("hooks"), Services(svc))
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	if err := a.Stop(); err != nil {
		t.Fatal(err)
	}
}

func TestAppsKeepIndependentDiscovery(t *testing.T) {
	first := service.New(service.Name("first"), service.Address("127.0.0.1:0"))
	second := service.New(service.Name("second"), service.Address("127.0.0.1:0"))
	for _, svc := range []service.Service{first, second} {
		if err := svc.Handle(&Identity{}); err != nil {
			t.Fatal(err)
		}
	}
	a := New(Services(first), Address("127.0.0.1:0"))
	b := New(Services(second), Address("127.0.0.1:0"))
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	defer a.Stop()
	if err := b.Start(); err != nil {
		t.Fatal(err)
	}
	defer b.Stop()
	for _, svc := range []service.Service{first, second} {
		var rsp IdentityResponse
		ctx := metadata.Set(context.Background(), "user", svc.Name())
		req := svc.Client().NewRequest(svc.Name(), "Identity.Read", &IdentityRequest{}, client.WithContentType("application/json"))
		if err := svc.Client().Call(ctx, req, &rsp); err != nil {
			t.Fatal(err)
		}
		if rsp.User != svc.Name() {
			t.Fatalf("identity = %q", rsp.User)
		}
	}
}
