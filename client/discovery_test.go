package client_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"go-micro.dev/v6/client"
	grpcclient "go-micro.dev/v6/client/grpc"
	merrors "go-micro.dev/v6/errors"
	"go-micro.dev/v6/registry"
	"go-micro.dev/v6/selector"
)

// No network or model is involved: discovery fails before dialing.
type failingDiscoverySelector struct {
	selector.Selector
	cause error
}

func (s failingDiscoverySelector) Select(string, ...selector.SelectOption) (selector.Next, error) {
	return nil, s.cause
}

func TestDiscoveryStatusMatchingAcrossClients(t *testing.T) {
	for _, transport := range []struct {
		name string
		new  func(...client.Option) client.Client
	}{
		{"rpc", client.NewClient},
		{"grpc", grpcclient.NewClient},
	} {
		for _, tc := range []struct {
			name     string
			cause    error
			sentinel error
			status   error
			code     int32
		}{
			{"missing", selector.ErrNotFound, registry.ErrNotFound, merrors.NotFound("", ""), 404},
			{"unavailable", fmt.Errorf("backend: %w", registry.ErrUnavailable), registry.ErrUnavailable, merrors.Unavailable("", ""), 503},
			{"no-nodes", selector.ErrNoneAvailable, client.ErrNoNodes, merrors.Unavailable("", ""), 503},
		} {
			t.Run(transport.name+"/"+tc.name, func(t *testing.T) {
				c := transport.new(client.Selector(failingDiscoverySelector{cause: tc.cause}))
				req := c.NewRequest("discovery-test", "Service.Call", nil)
				for _, operation := range []struct {
					name string
					run  func() error
				}{
					{"call", func() error { return c.Call(context.Background(), req, new(struct{})) }},
					{"stream", func() error {
						stream, err := c.Stream(context.Background(), req)
						if stream != nil {
							_ = stream.Close()
						}
						return err
					}},
				} {
					t.Run(operation.name, func(t *testing.T) {
						err := operation.run()
						if !errors.Is(err, tc.cause) || !errors.Is(err, tc.sentinel) {
							t.Errorf("lost discovery cause: %v", err)
						}
						var status *merrors.Error
						if !errors.As(err, &status) || status == nil || status.Code != tc.code {
							t.Fatalf("expected structured status %d, got %v", tc.code, err)
						}
						if !errors.Is(err, tc.status) {
							t.Errorf("status %d is not matchable using errors.Is: %v", tc.code, err)
						}
						opposite := merrors.NotFound("", "")
						if tc.code == 404 {
							opposite = merrors.Unavailable("", "")
						}
						if errors.Is(err, opposite) {
							t.Errorf("unexpected match with opposite discovery status: %v", err)
						}
					})
				}
			})
		}
	}
}
