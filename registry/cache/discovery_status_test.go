package cache

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"go-micro.dev/v6/registry"
)

func TestThrottledColdLookupPreservesDiscoveryCause(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"unavailable", fmt.Errorf("backend offline: %w", registry.ErrUnavailable)},
		{"unknown backend failure", errors.New("backend connection failed")},
		{"missing", registry.ErrNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := &mockRegistry{err: tc.err}
			c := New(mock, WithTTL(0), WithMinimumRetryInterval(time.Hour))
			defer c.Stop()

			for i := 0; i < 3; i++ {
				_, err := c.GetService("test.service")
				if !errors.Is(err, tc.err) {
					t.Errorf("lookup %d: got %v, want cause %v", i+1, err, tc.err)
				}
			}
			if got := mock.getCallCount(); got != 1 {
				t.Errorf("expected one backend lookup during throttling, got %d", got)
			}
		})
	}
}

func TestThrottledDiscoveryCauseIsServiceScopedAndClearedOnRefresh(t *testing.T) {
	backendErr := fmt.Errorf("backend offline: %w", registry.ErrUnavailable)
	mock := &mockRegistry{err: backendErr}
	c := New(mock, WithTTL(0), WithMinimumRetryInterval(time.Hour)).(*cache)
	defer c.Stop()

	if _, err := c.GetService("unavailable"); !errors.Is(err, backendErr) {
		t.Fatalf("initial failure: got %v, want %v", err, backendErr)
	}
	mock.err = registry.ErrNotFound
	if _, err := c.GetService("missing"); !errors.Is(err, registry.ErrNotFound) {
		t.Fatalf("missing service: got %v, want not found", err)
	}
	if _, err := c.GetService("unavailable"); !errors.Is(err, backendErr) {
		t.Fatalf("throttled failure: got %v, want %v", err, backendErr)
	}

	// Expire only the first attempt without sleeping, then simulate a
	// successful backend lookup with no registered services.
	c.Lock()
	attempt := c.lastRefreshAttempt["unavailable"]
	attempt.at = time.Now().Add(-2 * time.Hour)
	c.lastRefreshAttempt["unavailable"] = attempt
	c.Unlock()
	mock.err = nil
	for i := 0; i < 2; i++ {
		if _, err := c.GetService("unavailable"); !errors.Is(err, registry.ErrNotFound) {
			t.Errorf("lookup after recovery %d: got %v, want not found", i+1, err)
		}
	}
	if got := mock.getCallCount(); got != 3 {
		t.Errorf("expected three backend lookups, got %d", got)
	}
}
