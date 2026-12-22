package auth

import (
	"context"
	"testing"

	"go-micro.dev/v6/codec"
	"go-micro.dev/v6/errors"
	"go-micro.dev/v6/metadata"
	"go-micro.dev/v6/server"
)

type testRequest struct {
	service  string
	endpoint string
}

func (r testRequest) Service() string           { return r.service }
func (r testRequest) Method() string            { return "" }
func (r testRequest) Endpoint() string          { return r.endpoint }
func (r testRequest) ContentType() string       { return "" }
func (r testRequest) Header() map[string]string { return nil }
func (r testRequest) Body() interface{}         { return nil }
func (r testRequest) Read() ([]byte, error)     { return nil, nil }
func (r testRequest) Codec() codec.Reader       { return nil }
func (r testRequest) Stream() bool              { return false }

var _ server.Request = testRequest{}

func TestAuthHandlerRequiresAuthProvider(t *testing.T) {
	called := 0
	handler := AuthHandler(HandlerOptions{})(func(ctx context.Context, req server.Request, rsp interface{}) error {
		called++
		return nil
	})
	ctx := metadata.NewContext(context.Background(), metadata.Metadata{"Authorization": "Bearer test"})
	err := handler(ctx, testRequest{service: "greeter", endpoint: "Greeter.Hello"}, nil)
	if err == nil {
		t.Fatal("expected missing auth provider to fail closed")
	}
	if code := errors.FromError(err).Code; code != 500 {
		t.Fatalf("error code = %d, want 500; err = %v", code, err)
	}
	if called != 0 {
		t.Fatal("handler ran without an auth provider")
	}
}
