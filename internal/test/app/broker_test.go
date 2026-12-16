package app_test

import (
	"errors"
	"net/http"
	"sync/atomic"
	"testing"

	. "go-micro.dev/v6/app"
	"go-micro.dev/v6/broker"
	"go-micro.dev/v6/service"
)

type countedBroker struct {
	broker.Broker
	connects, disconnects     atomic.Int32
	connectErr, disconnectErr error
}

func (b *countedBroker) Connect() error {
	b.connects.Add(1)
	if b.connectErr != nil {
		return b.connectErr
	}
	return b.Broker.Connect()
}
func (b *countedBroker) Disconnect() error {
	b.disconnects.Add(1)
	return errors.Join(b.Broker.Disconnect(), b.disconnectErr)
}

func TestBrokerRemainsConnectedThroughShutdown(t *testing.T) {
	for _, rollback := range []bool{false, true} {
		name := "shutdown"
		if rollback {
			name = "rollback"
		}
		t.Run(name, func(t *testing.T) {
			b := &countedBroker{Broker: broker.NewMemoryBroker()}
			var first service.Service
			published := 0
			publish := func() error {
				err := first.Client().Options().Broker.Publish("shutdown", &broker.Message{Body: []byte("done")})
				if err == nil {
					published++
				}
				return err
			}
			first = service.New(service.Name("first"), service.Address("127.0.0.1:0"), service.BeforeStop(publish), service.AfterStop(publish))
			second := service.New(service.Name("second"), service.Address("127.0.0.1:0"))
			opts := []Option{Broker(b), Services(first, second)}
			if rollback {
				opts = append(opts, Web(http.NewServeMux()), Address("127.0.0.1:notaport"))
			}
			a := New(opts...)
			err := a.Start()
			if rollback && err == nil {
				t.Fatal("expected startup failure")
			}
			if !rollback && err != nil {
				t.Fatal(err)
			}
			if err = a.Stop(); err != nil {
				t.Fatal(err)
			}
			if err = a.Stop(); err != nil {
				t.Fatal(err)
			}
			if published != 2 {
				t.Fatalf("shutdown publications: %d, want 2", published)
			}
			if b.connects.Load() != 1 || b.disconnects.Load() != 1 {
				t.Fatalf("connect/disconnect counts: %d/%d", b.connects.Load(), b.disconnects.Load())
			}
			if err = b.Publish("shutdown", &broker.Message{}); err == nil {
				t.Fatal("broker remains connected after app stopped")
			}
		})
	}
}

func TestBrokerConnectionFailureDoesNotStartServices(t *testing.T) {
	failure := errors.New("connect failed")
	b := &countedBroker{Broker: broker.NewMemoryBroker(), connectErr: failure}
	started := false
	svc := service.New(service.Name("unstarted"), service.BeforeStart(func() error { started = true; return nil }))
	a := New(Broker(b), Services(svc))
	if err := a.Start(); !errors.Is(err, failure) {
		t.Fatalf("unexpected error: %v", err)
	}
	if started || b.disconnects.Load() != 0 {
		t.Fatal("failed connection started services or disconnected an unowned broker")
	}
}

func TestBrokerDisconnectErrorIsReturned(t *testing.T) {
	failure := errors.New("disconnect failed")
	b := &countedBroker{Broker: broker.NewMemoryBroker(), disconnectErr: failure}
	a := New(Broker(b))
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	if err := a.Stop(); !errors.Is(err, failure) {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := a.Stop(); !errors.Is(err, failure) {
		t.Fatalf("repeated stop lost error: %v", err)
	}
	if b.disconnects.Load() != 1 {
		t.Fatal("disconnected more than once")
	}
}
