package auth

import (
	"context"
	"testing"

	coreauth "go-micro.dev/v6/auth"
	"go-micro.dev/v6/errors"
	"go-micro.dev/v6/metadata"
	"go-micro.dev/v6/server"
)

type nilAccountProvider struct {
	coreauth.Auth
}

func (nilAccountProvider) Inspect(string) (*coreauth.Account, error) {
	return nil, nil
}

func TestRequiredAuthRejectsNilAccount(t *testing.T) {
	called := false
	handler := AuthHandler(AuthRequired(nilAccountProvider{}, nil))(func(context.Context, server.Request, interface{}) error {
		called = true
		return nil
	})
	ctx := metadata.NewContext(context.Background(), metadata.Metadata{"Authorization": "Bearer test"})
	err := handler(ctx, testRequest{service: "greeter", endpoint: "Greeter.Hello"}, nil)
	if err == nil || errors.FromError(err).Code != 401 {
		t.Errorf("error = %v, want unauthorized", err)
	}
	if called {
		t.Error("handler ran without an authenticated account")
	}
}

func TestPublicEndpointSkipsMissingProvider(t *testing.T) {
	called := false
	handler := AuthHandler(PublicEndpoints(nil, nil, []string{"Greeter.Hello"}))(func(context.Context, server.Request, interface{}) error {
		called = true
		return nil
	})
	if err := handler(context.Background(), testRequest{service: "greeter", endpoint: "Greeter.Hello"}, nil); err != nil || !called {
		t.Fatalf("public endpoint: called=%v, err=%v", called, err)
	}
}
