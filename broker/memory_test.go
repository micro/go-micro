package broker_test

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go-micro.dev/v6/broker"
)

func TestMemoryBroker(t *testing.T) {
	b := broker.NewMemoryBroker()

	if err := b.Connect(); err != nil {
		t.Fatalf("Unexpected connect error %v", err)
	}

	topic := "test"
	count := 10

	fn := func(p broker.Event) error {
		return nil
	}

	sub, err := b.Subscribe(topic, fn)
	if err != nil {
		t.Fatalf("Unexpected error subscribing %v", err)
	}

	for i := 0; i < count; i++ {
		message := &broker.Message{
			Header: map[string]string{
				"foo": "bar",
				"id":  fmt.Sprintf("%d", i),
			},
			Body: []byte(`hello world`),
		}

		if err := b.Publish(topic, message); err != nil {
			t.Fatalf("Unexpected error publishing %d", i)
		}
	}

	if err := sub.Unsubscribe(); err != nil {
		t.Fatalf("Unexpected error unsubscribing from %s: %v", topic, err)
	}

	if err := b.Disconnect(); err != nil {
		t.Fatalf("Unexpected connect error %v", err)
	}
}

func TestMemoryBrokerUnsubscribeIdempotentAndSynchronous(t *testing.T) {
	b := broker.NewMemoryBroker()
	if err := b.Connect(); err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer b.Disconnect()

	var kept atomic.Int64
	subKept, err := b.Subscribe("test", func(p broker.Event) error {
		kept.Add(1)
		return nil
	})
	if err != nil {
		t.Fatalf("subscribe kept: %v", err)
	}
	defer subKept.Unsubscribe()

	// Repeated and concurrent Unsubscribe calls must not deadlock.
	sub1, err := b.Subscribe("test", func(p broker.Event) error { return nil })
	if err != nil {
		t.Fatalf("subscribe sub1: %v", err)
	}
	done := make(chan struct{})
	go func() {
		var wg sync.WaitGroup
		for i := 0; i < 5; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_ = sub1.Unsubscribe()
			}()
		}
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("repeated Unsubscribe deadlocked")
	}

	// Unsubscribe must take effect immediately before the next Publish.
	for i := 0; i < 50; i++ {
		var delivered atomic.Int64
		sub, err := b.Subscribe("test", func(p broker.Event) error {
			delivered.Add(1)
			return nil
		})
		if err != nil {
			t.Fatalf("subscribe %d: %v", i, err)
		}
		if err := sub.Unsubscribe(); err != nil {
			t.Fatalf("unsubscribe %d: %v", i, err)
		}
		if err := b.Publish("test", &broker.Message{Body: []byte("ping")}); err != nil {
			t.Fatalf("publish %d: %v", i, err)
		}
		if got := delivered.Load(); got != 0 {
			t.Fatalf("iteration %d: unsubscribed handler still received %d message(s)", i, got)
		}
	}
	if got := kept.Load(); got != 50 {
		t.Fatalf("kept subscriber received %d messages, want 50", got)
	}

	// Unsubscribing from inside a handler must not deadlock.
	var selfSub broker.Subscriber
	var selfCalls atomic.Int64
	selfSub, err = b.Subscribe("self", func(p broker.Event) error {
		selfCalls.Add(1)
		return selfSub.Unsubscribe()
	})
	if err != nil {
		t.Fatalf("subscribe self: %v", err)
	}
	if err := b.Publish("self", &broker.Message{Body: []byte("once")}); err != nil {
		t.Fatalf("publish self 1: %v", err)
	}
	if err := b.Publish("self", &broker.Message{Body: []byte("twice")}); err != nil {
		t.Fatalf("publish self 2: %v", err)
	}
	if got := selfCalls.Load(); got != 1 {
		t.Fatalf("self-unsubscribing handler called %d times, want 1", got)
	}
}
