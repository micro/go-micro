package cache

import (
	"errors"
	"strconv"
	"testing"
	"time"
)

// The retry interval limits when an attempt can suppress a lookup, not how
// long its service name and error should remain in memory.
func TestExpiredRefreshAttemptsAreReclaimed(t *testing.T) {
	backendErr := errors.New("backend unavailable")
	mock := &mockRegistry{err: backendErr}
	const interval = time.Hour
	c := New(mock, WithTTL(-time.Second), WithMinimumRetryInterval(interval)).(*cache)
	defer c.Stop()

	// Model two cohorts without waiting for a real retry interval. Disable
	// watchers so the test isolates refresh bookkeeping.
	now := time.Now()
	for i := 0; i < 1024; i++ {
		c.lastRefreshAttempt["expired-"+strconv.Itoa(i)] = refreshAttempt{
			at: now.Add(-2 * interval), err: backendErr,
		}
	}
	recentErr := errors.New("previous backend failure")
	c.lastRefreshAttempt["recent"] = refreshAttempt{at: now, err: recentErr}

	if _, err := c.GetService("new"); !errors.Is(err, backendErr) {
		t.Fatalf("new lookup: got %v, want %v", err, backendErr)
	}
	if got := len(c.lastRefreshAttempt); got != 2 {
		t.Errorf("retained %d attempts, want only recent and new", got)
	}
	if _, err := c.GetService("recent"); !errors.Is(err, recentErr) {
		t.Errorf("recent lookup: got %v, want %v", err, recentErr)
	}
	if got := mock.getCallCount(); got != 1 {
		t.Errorf("recent attempt did not suppress refresh: got %d backend calls, want 1", got)
	}

	if _, err := c.GetService("expired-0"); !errors.Is(err, backendErr) {
		t.Errorf("expired lookup: got %v, want %v", err, backendErr)
	}
	if got := mock.getCallCount(); got != 2 {
		t.Errorf("expired attempt prevented refresh: got %d backend calls, want 2", got)
	}
}

func TestRefreshAttemptSweepCadence(t *testing.T) {
	backendErr := errors.New("backend unavailable")
	mock := &mockRegistry{err: backendErr}
	const interval = time.Hour
	c := New(mock, WithTTL(-time.Second), WithMinimumRetryInterval(interval)).(*cache)
	defer c.Stop()

	if _, err := c.GetService("first"); !errors.Is(err, backendErr) {
		t.Fatalf("first lookup: got %v, want %v", err, backendErr)
	}

	// Model an entry that expired after the first sweep. A refresh
	// inside the sweep interval must not scan the entire map again.
	now := time.Now()
	c.lastRefreshAttempt["old"] = refreshAttempt{at: now.Add(-2 * interval), err: backendErr}
	if _, err := c.GetService("second"); !errors.Is(err, backendErr) {
		t.Fatalf("second lookup: got %v, want %v", err, backendErr)
	}
	if _, ok := c.lastRefreshAttempt["old"]; !ok {
		t.Fatal("swept again inside the retry interval")
	}

	// Simulate the next sweep becoming due without sleeping.
	c.lastRefreshSweep = now.Add(-2 * interval)
	if _, err := c.GetService("third"); !errors.Is(err, backendErr) {
		t.Fatalf("third lookup: got %v, want %v", err, backendErr)
	}
	if _, ok := c.lastRefreshAttempt["old"]; ok {
		t.Error("expired attempt retained after next sweep")
	}
	if got := len(c.lastRefreshAttempt); got != 3 {
		t.Errorf("retained %d attempts, want three recent attempts", got)
	}
}

func TestRefreshAttemptSweepWithRetryDisabled(t *testing.T) {
	backendErr := errors.New("backend unavailable")
	mock := &mockRegistry{err: backendErr}
	c := New(mock, WithTTL(-time.Second), WithMinimumRetryInterval(-time.Second)).(*cache)
	defer c.Stop()

	for _, name := range []string{"first", "second", "second"} {
		if _, err := c.GetService(name); !errors.Is(err, backendErr) {
			t.Fatalf("lookup %q: got %v, want %v", name, err, backendErr)
		}
	}
	if got := mock.getCallCount(); got != 3 {
		t.Errorf("got %d backend calls, want 3 with retry disabled", got)
	}
	if got := len(c.lastRefreshAttempt); got != 1 {
		t.Errorf("retained %d attempts, want only latest", got)
	}
}
