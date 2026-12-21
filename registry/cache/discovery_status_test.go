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
