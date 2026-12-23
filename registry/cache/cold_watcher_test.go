package cache

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"go-micro.dev/v6/registry"
)

// A cold failed lookup has no cached service for a watcher to update.
// Keep distinct misses from creating long-lived per-name watcher loops.
func TestColdFailedLookupsDoNotStartWatchers(t *testing.T) {
	for _, backendErr := range []error{registry.ErrNotFound, registry.ErrUnavailable} {
		t.Run(backendErr.Error(), func(t *testing.T) {
			mock := &mockRegistry{err: backendErr}
			c := New(mock, WithTTL(time.Minute), WithMinimumRetryInterval(time.Hour)).(*cache)
			defer c.Stop()

			const names = 64
			for i := 0; i < names; i++ {
				name := "missing-" + strconv.Itoa(i)
				for j := 0; j < 2; j++ {
					if _, err := c.GetService(name); !errors.Is(err, backendErr) {
						t.Fatalf("lookup %q: got %v, want %v", name, err, backendErr)
					}
				}
			}
			c.RLock()
			watched := len(c.watched)
			c.RUnlock()
			if watched != 0 {
				t.Errorf("cold failures retained %d watcher names, want 0", watched)
			}
			if got := mock.getCallCount(); got != names {
				t.Errorf("backend calls = %d, want %d (one per distinct name)", got, names)
			}
		})
	}
}

// A service must still acquire a watcher once its first successful lookup
// publishes a cache entry, even if its initial lookup failed.
func TestColdLookupStartsWatcherAfterRecovery(t *testing.T) {
	mock := &mockRegistry{err: registry.ErrNotFound}
	c := New(mock, WithTTL(time.Minute), WithMinimumRetryInterval(time.Hour)).(*cache)
	defer c.Stop()
	const name = "recovering"

	if _, err := c.GetService(name); !errors.Is(err, registry.ErrNotFound) {
		t.Fatalf("initial lookup: %v", err)
	}

	// Advance the retry eligibility without sleeping.
	c.Lock()
	attempt := c.lastRefreshAttempt[name]
	attempt.at = time.Now().Add(-2 * time.Hour)
	c.lastRefreshAttempt[name] = attempt
	c.Unlock()

	mock.err = nil
	mock.services = []*registry.Service{{
		Name: name, Version: "v1",
		Nodes: []*registry.Node{{Id: "node", Address: "localhost:9000"}},
	}}
	if got, err := c.GetService(name); err != nil || len(got) != 1 {
		t.Fatalf("recovered lookup: %v, %v", got, err)
	}
	c.RLock()
	watched := c.watched[name]
	c.RUnlock()
	if !watched {
		t.Fatal("successful recovery did not start a watcher")
	}
	if got := mock.getCallCount(); got != 2 {
		t.Errorf("backend calls = %d, want 2", got)
	}
}
