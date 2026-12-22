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
