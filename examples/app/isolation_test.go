package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"go-micro.dev/v6/agent"
	"go-micro.dev/v6/client"
	microerrors "go-micro.dev/v6/errors"
	"go-micro.dev/v6/metadata"
	"go-micro.dev/v6/model"
	"go-micro.dev/v6/server"
)

func TestUsersAreIsolated(t *testing.T) {
	alice := startTestApp(t, config{Demo: true})
	bob := strings.Replace(alice, "alice:alice-demo@", "bob:bob-demo@", 1)
	request(t, alice, "/api/tasks", `{"title":"Alice private task"}`, 200)
	request(t, bob, "/api/tasks", `{"title":"Bob private task"}`, 200)
	for _, path := range []string{"/api/tasks", "/api/chat"} {
		body := ""
		if path == "/api/chat" {
			body = `{"message":"list tasks"}`
		}
		a := string(request(t, alice, path, body, 200))
		b := string(request(t, bob, path, body, 200))
		if !strings.Contains(a, "Alice private task") || strings.Contains(a, "Bob private task") {
			t.Fatal("Alice sees wrong tasks:", a)
		}
		if !strings.Contains(b, "Bob private task") || strings.Contains(b, "Alice private task") {
			t.Fatal("Bob sees wrong tasks:", b)
		}
	}
	request(t, bob, "/api/tasks/complete", `{"id":1}`, 404)
	request(t, bob, "/api/chat", `{"message":"complete task 1"}`, 200)
	var tasks ListResponse
	if err := json.Unmarshal(request(t, alice, "/api/tasks", "", 200), &tasks); err != nil {
		t.Fatal(err)
	}
	if tasks.Tasks[0].Done {
		t.Fatal("agent changed another user's task")
	}
	request(t, alice, "/api/chat", `{"message":"Alice secret phrase"}`, 200)
	a := string(request(t, alice, "/api/chat", `{"message":"conversation"}`, 200))
	b := string(request(t, bob, "/api/chat", `{"message":"conversation"}`, 200))
	if !strings.Contains(a, "Alice secret phrase") || strings.Contains(b, "Alice secret phrase") {
		t.Fatal("conversation isolation failed")
	}
	// Neither a header nor a body field can select someone else's identity.
	req, _ := http.NewRequest(http.MethodGet, bob+"/api/tasks", nil)
	req.Header.Set("Tasks-User", "alice")
	rsp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer rsp.Body.Close()
	if err := json.NewDecoder(rsp.Body).Decode(&tasks); err != nil {
		t.Fatal(err)
	}
	if len(tasks.Tasks) != 1 || tasks.Tasks[0].Title != "Bob private task" {
		t.Fatal("spoofed identity accepted")
	}
	request(t, bob, "/api/tasks/complete", `{"id":1,"user":"alice"}`, 400)
	unauth := strings.Replace(alice, "alice:alice-demo@", "", 1)
	request(t, unauth, "/api/tasks", "", 401)
	request(t, unauth, "/api/chat", `{"message":"list tasks"}`, 401)
}

type streamingModel struct {
	demoModel
	release  <-chan struct{}
	canceled chan<- struct{}
}

func (m *streamingModel) Generate(ctx context.Context, req *model.Request, opts ...model.GenerateOption) (*model.Response, error) {
	if f := model.NewGenerateOptions(opts...).OnToken; f != nil {
		f("Checking tasks…")
	}
	select {
	case <-ctx.Done():
		if m.canceled != nil {
			close(m.canceled)
		}
		return nil, ctx.Err()
	case <-m.release:
		return m.demoModel.Generate(ctx, req)
	}
}
func streamRequest(t *testing.T, base string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, base+"/api/chat", strings.NewReader(`{"message":"add task Streamed task"}`))
	req.Header.Set("Accept", "text/event-stream")
	rsp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if rsp.StatusCode != http.StatusOK {
		rsp.Body.Close()
		t.Fatalf("stream status %d", rsp.StatusCode)
	}
	return rsp
}
func TestStreamingRunsExistingAgentTools(t *testing.T) {
	release := make(chan struct{})
	model.Register("test-progress", func(opts ...model.Option) model.Model {
		return &streamingModel{demoModel: demoModel{opts: model.NewOptions(opts...)}, release: release}
	})
	base := startTestApp(t, config{Provider: "test-progress"})
	rsp := streamRequest(t, base)
	defer rsp.Body.Close()
	scanner := bufio.NewScanner(rsp.Body)
	// Read the progress event while the provider is still blocked. This proves
	// the HTTP bridge flushes before tool execution and final completion.
	if !scanner.Scan() || scanner.Text() != "event: token" {
		close(release)
		t.Fatal("no early token event")
	}
	close(release)
	var events []string
	for scanner.Scan() {
		if strings.HasPrefix(scanner.Text(), "event: ") {
			events = append(events, strings.TrimPrefix(scanner.Text(), "event: "))
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(events) != "[tool_start tool_end done]" {
		t.Fatalf("unexpected events: %v", events)
	}
	if !strings.Contains(string(request(t, base, "/api/tasks", "", 200)), "Streamed task") {
		t.Fatal("stream did not call task service")
	}
}
func TestDisconnectCancelsAgent(t *testing.T) {
	canceled := make(chan struct{})
	release := make(chan struct{})
	model.Register("test-cancel", func(opts ...model.Option) model.Model {
		return &streamingModel{demoModel: demoModel{opts: model.NewOptions(opts...)}, release: release, canceled: canceled}
	})
	base := startTestApp(t, config{Provider: "test-cancel"})
	rsp := streamRequest(t, base)
	scanner := bufio.NewScanner(rsp.Body)
	if !scanner.Scan() {
		t.Fatal("no early token")
	}
	rsp.Body.Close()
	select {
	case <-canceled:
	case <-time.After(3 * time.Second):
		close(release)
		t.Fatal("disconnect did not cancel model")
	}
	var tasks ListResponse
	if err := json.Unmarshal(request(t, base, "/api/tasks", "", 200), &tasks); err != nil {
		t.Fatal(err)
	}
	if len(tasks.Tasks) != 0 {
		t.Fatal("canceled operation created a task")
	}
}

func TestRPCRejectsForgedIdentity(t *testing.T) {
	a, err := newApplication(config{Demo: true, Address: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	if err = a.Start(); err != nil {
		t.Fatal(err)
	}
	defer a.Stop()
	c := a.Options().Services[0].Client()
	ctx := metadata.Set(context.Background(), "tasks-user", "alice")
	var rsp ListResponse
	if err = c.Call(ctx, c.NewRequest("tasks", "Tasks.List", &ListRequest{}, client.WithContentType("application/json")), &rsp); err == nil || microerrors.FromError(err).Code != 401 {
		t.Fatalf("expected authentication rejection, got %v", err)
	}
}

func TestAgentHasOneHostWithIndependentConcurrentSessions(t *testing.T) {
	a, err := newApplication(config{Demo: true, Address: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Options().Agents) != 1 || a.Options().Agents[0].Name() != "organizer" {
		t.Fatal("expected one agent definition")
	}
	if err = a.Start(); err != nil {
		t.Fatal(err)
	}
	defer a.Stop()
	if _, err = a.Options().Registry.GetService("organizer"); err != nil {
		t.Fatal("agent host not registered:", err)
	}
	base := "http://alice:alice-demo@" + a.Options().Address
	bob := strings.Replace(base, "alice:alice-demo@", "bob:bob-demo@", 1)
	var wg sync.WaitGroup
	for _, test := range []struct{ base, secret string }{{base, "Alice concurrent secret"}, {bob, "Bob concurrent secret"}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 3; i++ {
				request(t, test.base, "/api/chat", fmt.Sprintf(`{"message":%q}`, test.secret), 200)
			}
		}()
	}
	wg.Wait()
	aliceHistory := string(request(t, base, "/api/chat", `{"message":"conversation"}`, 200))
	bobHistory := string(request(t, bob, "/api/chat", `{"message":"conversation"}`, 200))
	if !strings.Contains(aliceHistory, "Alice concurrent secret") || strings.Contains(aliceHistory, "Bob concurrent secret") || !strings.Contains(bobHistory, "Bob concurrent secret") || strings.Contains(bobHistory, "Alice concurrent secret") {
		t.Fatal("concurrent session histories crossed")
	}
}

func TestRPCSessionIsBoundToIdentity(t *testing.T) {
	ctx := metadata.Set(context.Background(), "tasks-user", "alice")
	ctx = metadata.Set(ctx, "tasks-access", "test-key")
	ctx = agent.WithSession(ctx, "bob")
	wrapper := authorizeRPC("test-key")
	handler := wrapper(func(ctx context.Context, _ server.Request, _ any) error {
		session, _ := metadata.Get(ctx, "Micro-Session")
		if session != "alice" {
			t.Fatalf("user selected another session: %s", session)
		}
		return nil
	})
	if err := handler(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}
}
