package grpc

import (
	"context"
	"reflect"
	"testing"

	"go-micro.dev/v6/registry"
)

type testHandler struct{}

type testRequest struct {
	ID     string `json:"id" description:"Account ID"`
	Cursor string `json:",omitempty" description:"Next page"`
	Hidden string `json:"-" description:"Hidden"`
}

type testResponse struct {
	Value string `json:"value" description:"Response only"`
}

func (t *testHandler) Test(ctx context.Context, req *testRequest, rsp *testResponse) error {
	return nil
}

func TestExtractEndpoint(t *testing.T) {
	handler := &testHandler{}
	typ := reflect.TypeOf(handler)

	var endpoints []*registry.Endpoint

	for m := 0; m < typ.NumMethod(); m++ {
		if e := extractEndpoint(typ.Method(m)); e != nil {
			endpoints = append(endpoints, e)
		}
	}

	if i := len(endpoints); i != 1 {
		t.Errorf("Expected 1 endpoint, have %d", i)
	}

	if endpoints[0].Name != "Test" {
		t.Errorf("Expected handler Test, got %s", endpoints[0].Name)
	}

	if got := endpoints[0].Metadata; !reflect.DeepEqual(got, map[string]string{
		"request.description.id":     "Account ID",
		"request.description.Cursor": "Next page",
	}) {
		t.Errorf("unexpected endpoint metadata: %v", got)
	}

	if endpoints[0].Request == nil {
		t.Error("Expected non nil request")
	}

	if endpoints[0].Response == nil {
		t.Error("Expected non nil request")
	}

	if endpoints[0].Request.Name != "testRequest" {
		t.Errorf("Expected testRequest got %s", endpoints[0].Request.Name)
	}

	if endpoints[0].Response.Name != "testResponse" {
		t.Errorf("Expected testResponse got %s", endpoints[0].Response.Name)
	}

	if endpoints[0].Request.Type != "testRequest" {
		t.Errorf("Expected testRequest type got %s", endpoints[0].Request.Type)
	}

	if endpoints[0].Response.Type != "testResponse" {
		t.Errorf("Expected testResponse type got %s", endpoints[0].Response.Type)
	}
}
