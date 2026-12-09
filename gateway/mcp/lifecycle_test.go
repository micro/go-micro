package mcp

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-micro.dev/v6/auth"
	"go-micro.dev/v6/registry"
	"go-micro.dev/v6/service"
)

func TestCatalogExcludesFrameworkToolsByDefault(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		s, err := NewServer(Options{Registry: registry.NewMemoryRegistry(), FrameworkTools: enabled})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, tool := range s.GetTools() {
			if tool.Name == "micro_store_write" {
				found = true
			}
		}
		if found != enabled {
			t.Fatalf("framework tool exposed=%v, opt-in=%v", found, enabled)
		}
		_ = s.Stop()
	}
}

func TestExposedListenerRequiresAuthentication(t *testing.T) {
	for _, addr := range []string{":3000", "0.0.0.0:3000", "example.com:3000"} {
		if _, err := NewServer(Options{Address: addr, Registry: registry.NewMemoryRegistry()}); err == nil {
			t.Fatalf("accepted unauthenticated %s", addr)
		}
	}
	for _, opts := range []Options{
		{Address: "127.0.0.1:0"},
		{Address: ":3000", AuthFunc: func(*http.Request) error { return nil }},
		{Address: ":3000", AllowUnauthenticated: true},
	} {
		opts.Registry = registry.NewMemoryRegistry()
		s, err := NewServer(opts)
		if err != nil {
			t.Fatal(err)
		}
		_ = s.Stop()
	}
}

func TestWithMCPReportsBindError(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	o := service.Options{Registry: registry.NewMemoryRegistry(), Context: context.Background()}
	WithMCP(listener.Addr().String())(&o)
	if err = o.AfterStart[0](); err == nil {
		t.Fatal("listener conflict was ignored")
	}
}

func TestWithMCPStopsListener(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	_ = listener.Close()
	o := service.Options{Registry: registry.NewMemoryRegistry(), Context: context.Background()}
	WithMCP(addr)(&o)
	if err = o.AfterStart[0](); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = o.BeforeStop[0]() })
	httpClient := &http.Client{Timeout: time.Second}
	response, err := httpClient.Get("http://" + addr + "/health")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if err = o.BeforeStop[0](); err != nil {
		t.Fatal(err)
	}
	if _, err = httpClient.Get("http://" + addr + "/health"); err == nil {
		t.Fatal("listener survived service stop")
	}
}

func TestEmbeddedHandlerAuthenticatesCatalog(t *testing.T) {
	h := NewHandler(NewManualResolver(), WithAuthFunc(func(r *http.Request) error {
		if r.Header.Get("Authorization") != "Bearer test" {
			return errors.New("denied")
		}
		return nil
	}))
	for _, token := range []string{"", "Bearer test"} {
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		req.Header.Set("Authorization", token)
		rsp := httptest.NewRecorder()
		h.ServeHTTP(rsp, req)
		want := 200
		if token == "" {
			want = 401
		}
		if rsp.Code != want {
			t.Fatalf("status %d, want %d", rsp.Code, want)
		}
	}
}

func TestAuthProviderProtectsCatalogAndTransports(t *testing.T) {
	s := newTestServer(Options{Auth: &mockAuth{accounts: map[string]*auth.Account{"valid": {ID: "caller"}}}})
	handler := s.handler()
	for _, path := range []string{"/mcp/tools", "/mcp", "/mcp/ws"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rsp := httptest.NewRecorder()
		handler.ServeHTTP(rsp, req)
		if rsp.Code != http.StatusUnauthorized {
			t.Fatalf("%s: got %d", path, rsp.Code)
		}
	}
	req := httptest.NewRequest(http.MethodGet, "/mcp/tools", nil)
	req.Header.Set("Authorization", "Bearer valid")
	rsp := httptest.NewRecorder()
	handler.ServeHTTP(rsp, req)
	if rsp.Code != http.StatusOK {
		t.Fatalf("valid token: %d", rsp.Code)
	}
}
