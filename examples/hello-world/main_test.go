package main

import (
	"context"
	"testing"
	"time"

	"go-micro.dev/v6"
	"go-micro.dev/v6/broker"
	"go-micro.dev/v6/client"
	"go-micro.dev/v6/registry"
	"go-micro.dev/v6/selector"
	"go-micro.dev/v6/service"
)

func TestGreeterRPC(t *testing.T) {
	reg := registry.NewMemoryRegistry()
	br := broker.NewMemoryBroker()
	svc := micro.NewService("greeter",
		micro.Address("127.0.0.1:0"),
		service.Broker(br),
		service.Registry(reg),
	)
	if err := svc.Handle(new(Greeter)); err != nil {
		t.Fatal(err)
	}
	if err := svc.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := svc.Stop(); err != nil {
			t.Error(err)
		}
	})

	// A separate client, with the default network RPC path, discovers the service.
	cl := client.NewClient(
		client.Registry(reg),
		client.Selector(selector.NewSelector(selector.Registry(reg))),
		client.Broker(br),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req := cl.NewRequest("greeter", "Greeter.Hello", &Request{Name: "Alice"})
	var rsp Response
	if err := cl.Call(ctx, req, &rsp); err != nil {
		t.Fatal(err)
	}
	if rsp.Message != "Hello Alice" {
		t.Fatalf("greeting = %q, want Hello Alice", rsp.Message)
	}
}
