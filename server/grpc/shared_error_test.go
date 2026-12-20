package grpc

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"go-micro.dev/v6/errors"
	"go-micro.dev/v6/server"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type SharedErrorHandler struct {
	err *errors.Error
}

func (h *SharedErrorHandler) Unary(context.Context, *emptypb.Empty, *emptypb.Empty) error {
	return fmt.Errorf("wrapped: %w", h.err)
}

func (h *SharedErrorHandler) Stream(context.Context, server.Stream) error {
	return fmt.Errorf("wrapped: %w", h.err)
}

// Exercise the actual unary and streaming handler paths synchronously, using
// the same in-process stream adapter as reflection dispatch.
func sharedErrorCall(t *testing.T, shared *errors.Error) func(string) error {
	t.Helper()
	g := newGRPCServer().(*grpcServer)
	if err := g.Handle(g.NewHandler(&SharedErrorHandler{err: shared})); err != nil {
		t.Fatal(err)
	}
	svc := g.rpc.serviceMap["SharedErrorHandler"]
	if svc == nil || svc.method["Unary"] == nil || svc.method["Stream"] == nil {
		t.Fatal("shared error handlers not registered")
	}
	return func(method string) error {
		ctx := context.Background()
		stream := &reflectServerStream{
			ctx:  ctx,
			dec:  func(interface{}) error { return nil },
			send: func(interface{}) error { return nil },
		}
		if method == "Stream" {
			return g.processStream(stream, svc, svc.method[method], defaultContentType, ctx)
		}
		return g.processRequest(stream, svc, svc.method[method], defaultContentType, ctx)
	}
}

func TestSharedStructuredErrorUnchanged(t *testing.T) {
	for _, method := range []string{"Unary", "Stream"} {
		t.Run(method, func(t *testing.T) {
			const original = "bad\xffdetail"
			shared := &errors.Error{Code: 429, Detail: original, Reason: "QUOTA", Domain: "billing"}
			call := sharedErrorCall(t, shared)
			st := status.Convert(call(method))
			if st.Code() != codes.ResourceExhausted {
				t.Fatalf("status = %v, want ResourceExhausted", st)
			}
			details := st.Details()
			if len(details) != 1 {
				t.Fatalf("details = %v, want one structured error", details)
			}
			got, ok := details[0].(*errors.Error)
			if !ok || got.Detail != "baddetail" || got.Reason != "QUOTA" || got.Domain != "billing" {
				t.Fatalf("details = %v, want sanitized detail and original reason/domain", details)
			}
			if shared.Detail != original {
				t.Errorf("handler-owned detail mutated: %q, want %q", shared.Detail, original)
			}
		})
	}
}

func TestSharedStructuredErrorConcurrent(t *testing.T) {
	shared := &errors.Error{Code: 429, Detail: "quota exceeded", Reason: "QUOTA", Domain: "billing"}
	call := sharedErrorCall(t, shared)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		method := "Unary"
		if i%2 == 0 {
			method = "Stream"
		}
		wg.Add(1)
		go func(method string) {
			defer wg.Done()
			<-start
			for j := 0; j < 10; j++ {
				if st := status.Convert(call(method)); st.Code() != codes.ResourceExhausted {
					t.Errorf("%s: status = %v, want ResourceExhausted", method, st)
				}
			}
		}(method)
	}
	close(start)
	wg.Wait()
}
