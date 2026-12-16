package mcp

import (
	"context"
	"net"
	"net/http/httptest"
	"strings"
	"testing"

	"go-micro.dev/v6/registry"
	"go-micro.dev/v6/server"
	"google.golang.org/grpc"
	helloworld "google.golang.org/grpc/examples/helloworld/helloworld"
	"google.golang.org/grpc/reflection"
)

type GatewayRequest struct {
	Name string `json:"name"`
}
type GatewayReply struct {
	Message string `json:"message"`
}
type GatewayGreeter struct{}

func (*GatewayGreeter) Hello(_ context.Context, req *GatewayRequest, rsp *GatewayReply) error {
	rsp.Message = "hello " + req.Name
	return nil
}

func TestServiceAndReflectedMCPRoundTrip(t *testing.T) {
	for _, reflected := range []bool{false, true} {
		name := "service"
		if reflected {
			name = "grpc"
		}
		t.Run(name, func(t *testing.T) {
			reg := registry.NewMemoryRegistry()
			opts := Options{Registry: reg}
			tool := "greeting.GatewayGreeter.Hello"
			if reflected {
				lis, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				upstream := grpc.NewServer()
				helloworld.RegisterGreeterServer(upstream, reflectedGreeter{})
				reflection.Register(upstream)
				go upstream.Serve(lis)
				t.Cleanup(upstream.Stop)
				opts.ReflectedGRPCTargets = []ReflectedGRPCTarget{{Name: "demo", Address: lis.Addr().String()}}
				tool = "demo.helloworld_Greeter.SayHello"
			} else {
				upstream := server.NewServer(server.Name("greeting"), server.Address("127.0.0.1:0"), server.Registry(reg))
				if err := upstream.Handle(upstream.NewHandler(&GatewayGreeter{})); err != nil {
					t.Fatal(err)
				}
				if err := upstream.Start(); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = upstream.Stop() })
			}
			opts.Scopes = map[string][]string{tool: {"greeting:read"}}
			opts.CircuitBreaker = &CircuitBreakerConfig{}
			opts.RateLimit = &RateLimitConfig{RequestsPerSecond: 10, Burst: 10}
			gateway, err := NewServer(opts)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = gateway.Stop() })
			gateway.limitersMu.RLock()
			limiter := gateway.limiters[tool]
			gateway.limitersMu.RUnlock()
			gateway.toolsMu.RLock()
			scopes := gateway.tools[tool].Scopes
			gateway.toolsMu.RUnlock()
			if len(scopes) != 1 || scopes[0] != "greeting:read" {
				t.Fatal("tool missing scope policy")
			}
			gateway.breakersMu.RLock()
			breaker := gateway.breakers[tool]
			gateway.breakersMu.RUnlock()
			if breaker == nil {
				t.Fatal("tool missing circuit breaker")
			}
			if limiter == nil {
				t.Fatal("tool missing rate limiter")
			}
			httpServer := httptest.NewServer(gateway.handler())
			t.Cleanup(httpServer.Close)
			rsp, data := rpcRequest(t, httpServer, "", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`)
			session := rsp.Header.Get(mcpSessionHeader)
			if session == "" {
				t.Fatalf("initialize: %s", data)
			}
			_, data = rpcRequest(t, httpServer, session, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
			if !strings.Contains(string(data), tool) || strings.Contains(string(data), "micro_store_write") {
				t.Fatalf("catalog: %s", data)
			}
			_, data = rpcRequest(t, httpServer, session, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"`+tool+`","arguments":{"name":"Ada"}}}`)
			if !strings.Contains(string(data), "hello Ada") {
				t.Fatalf("call: %s", data)
			}
		})
	}
}
