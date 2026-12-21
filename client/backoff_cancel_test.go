package client_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"go-micro.dev/v6/client"
	grpcclient "go-micro.dev/v6/client/grpc"
	"go-micro.dev/v6/errors"
	"go-micro.dev/v6/registry"
	"go-micro.dev/v6/selector"
)

// Return a selection error rather than performing any network I/O. The
// notification exposes an attempt to select a node after cancellation.
type backoffSelector struct {
	selector.Selector
	selected chan struct{}
}

func (s *backoffSelector) Select(string, ...selector.SelectOption) (selector.Next, error) {
	return func() (*registry.Node, error) {
		s.selected <- struct{}{}
		return nil, selector.ErrNoneAvailable
	}, nil
}

func TestCancelledBackoffDoesNotSelectNode(t *testing.T) {
	t.Setenv("MICRO_PROXY", "")
	t.Setenv("MICRO_NETWORK", "")
	t.Setenv("MICRO_NETWORK_ADDRESS", "")

	for _, impl := range []struct {
		name string
		new  func(...client.Option) client.Client
	}{
		{"rpc", client.NewClient},
		{"grpc", grpcclient.NewClient},
	} {
		for _, method := range []string{"call", "stream"} {
			for _, delay := range []time.Duration{0, time.Hour} {
				t.Run(impl.name+"/"+method+"/"+delay.String(), func(t *testing.T) {
					s := &backoffSelector{}
					// Construct outside the bubble: the default response cache
					// starts its own long-lived janitor goroutine.
					c := impl.new(client.Selector(s))
					synctest.Test(t, func(t *testing.T) {
						s.selected = make(chan struct{}, 1)
						ctx, cancel := context.WithCancel(context.Background())
						defer cancel()
						req := c.NewRequest("backoff-test", "Test.Call", nil)
						opts := []client.CallOption{
							client.WithRetries(2),
							client.WithRetry(func(context.Context, client.Request, int, error) (bool, error) {
								t.Error("retried after cancellation")
								return false, nil
							}),
							client.WithBackoff(func(context.Context, client.Request, int) (time.Duration, error) {
								if delay == 0 {
									cancel()
								} else {
									go func() {
										time.Sleep(time.Second)
										cancel()
									}()
								}
								return delay, nil
							}),
						}
						var err error
						if method == "call" {
							err = c.Call(ctx, req, new(struct{}), opts...)
						} else {
							_, err = c.Stream(ctx, req, opts...)
						}
						if e := errors.FromError(err); e == nil || e.Code != 408 {
							t.Errorf("expected cancellation status 408, got %v", err)
						}

						// Advance virtual time past any abandoned backoff timer,
						// then wait for runnable workers, not wall-clock sleeps.
						time.Sleep(delay + time.Second)
						synctest.Wait()
						select {
						case <-s.selected:
							t.Error("selected a node after cancellation")
						default:
						}
					})
				})
			}
		}
	}
}
