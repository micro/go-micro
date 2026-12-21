package backoff

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		for _, delay := range []time.Duration{-time.Second, 0, time.Second} {
			if err := Wait(context.Background(), delay); err != nil {
				t.Fatal(err)
			}
		}
		if elapsed := time.Since(start); elapsed != time.Second {
			t.Fatalf("waited %v, want 1s", elapsed)
		}
	})
}

func TestWaitCancelled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		start := time.Now()
		done := make(chan error, 1)
		go func() {
			done <- Wait(ctx, time.Hour)
		}()
		synctest.Wait()
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v, want context.Canceled", err)
		}
		for _, delay := range []time.Duration{-time.Second, 0, time.Hour} {
			if err := Wait(ctx, delay); !errors.Is(err, context.Canceled) {
				t.Fatalf("delay %v: got %v, want context.Canceled", delay, err)
			}
		}
		if elapsed := time.Since(start); elapsed != 0 {
			t.Fatalf("cancelled wait took %v", elapsed)
		}
	})
}
