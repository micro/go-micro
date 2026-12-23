package client_test

import (
	"context"
	"errors"
	"testing"
	"time"

	nserver "github.com/nats-io/nats-server/v2/server"
	gonats "github.com/nats-io/nats.go"
	"go-micro.dev/v6/client"
	grpcclient "go-micro.dev/v6/client/grpc"
	merrors "go-micro.dev/v6/errors"
	"go-micro.dev/v6/registry"
	natsregistry "go-micro.dev/v6/registry/nats"
	"go-micro.dev/v6/selector"
)

// TestDiscoveryStatusAfterNATSShutdown exercises the real registry and default
// selector through both client APIs. No RPC server or model is needed: all
// requests fail during discovery, before dialing a service.
func TestDiscoveryStatusAfterNATSShutdown(t *testing.T) {
	srv, err := nserver.NewServer(&nserver.Options{Host: "127.0.0.1", Port: -1})
	if err != nil {
		t.Fatal(err)
	}
	go srv.Start()
	t.Cleanup(func() {
		srv.Shutdown()
		srv.WaitForShutdown()
	})
	if !srv.ReadyForConnections(10 * time.Second) {
		t.Fatal("NATS server did not become ready")
	}

	closed := make(chan struct{}, 1)
	opts := gonats.GetDefaultOptions()
	opts.AllowReconnect = false
	opts.ClosedCB = func(*gonats.Conn) {
		select {
		case closed <- struct{}{}:
		default:
		}
	}
	r := natsregistry.NewNatsRegistry(
		registry.Addrs(srv.ClientURL()),
		registry.Timeout(100*time.Millisecond),
		natsregistry.NatsOptions(opts),
	)

	clients := []struct {
		name string
		c    client.Client
	}{
		{name: "rpc"},
		{name: "grpc"},
	}
	for i, newClient := range []func(...client.Option) client.Client{client.NewClient, grpcclient.NewClient} {
		s := selector.NewSelector(selector.Registry(r))
		t.Cleanup(func() { _ = s.Close() })
		clients[i].c = newClient(client.Registry(r), client.Selector(s), client.Retries(0), client.RequestTimeout(3*time.Second))
	}

	check := func(name string, code int32, sentinel, status, opposite error) {
		t.Helper()
		for _, entry := range clients {
			for _, streaming := range []bool{false, true} {
				operation := "call"
				if streaming {
					operation = "stream"
				}
				t.Run(name+"/"+entry.name+"/"+operation, func(t *testing.T) {
					ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
					defer cancel()
					// Each phase uses a distinct service name, so a negative
					// cache entry from the healthy phase cannot mask the outage.
					req := entry.c.NewRequest("nats-discovery-"+name, "Service.Call", nil)
					var err error
					if streaming {
						stream, streamErr := entry.c.Stream(ctx, req)
						if stream != nil {
							_ = stream.Close()
						}
						err = streamErr
					} else {
						err = entry.c.Call(ctx, req, new(struct{}))
					}
					var structured *merrors.Error
					if !errors.As(err, &structured) || structured == nil || structured.Code != code {
						t.Fatalf("expected discovery status %d, got %v", code, err)
					}
					if !errors.Is(err, sentinel) || !errors.Is(err, status) || errors.Is(err, opposite) {
						t.Fatalf("unexpected discovery error matching: %v", err)
					}
				})
			}
		}
	}

	check("missing", 404, registry.ErrNotFound, merrors.NotFound("", ""), merrors.Unavailable("", ""))

	srv.Shutdown()
	srv.WaitForShutdown()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("NATS connection did not close after server shutdown")
	}

	check("unavailable", 503, registry.ErrUnavailable, merrors.Unavailable("", ""), merrors.NotFound("", ""))
}
