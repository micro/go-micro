package mcp

import (
	"context"
	"reflect"
	"testing"

	"go-micro.dev/v6/model"
	"go-micro.dev/v6/registry"
	"go-micro.dev/v6/server"
)

type DescribedRequest struct {
	UserID   string   `json:"user_id,omitempty" description:"Stable account identifier"`
	Limit    int      `json:"limit"`
	Cursor   string   `json:",omitempty" description:"Opaque pagination cursor"`
	Internal string   `json:"-" description:"Not exposed"`
	Name     string   `description:"Display name"`
	Secret   string   `json:"secret" description:"Original description"`
	Tags     []string `json:"tags" description:"Labels to match"`
	private  string   `description:"Unexported"`
}

type DescribedReply struct {
	Output string `json:"output" description:"Response only"`
}

type DescribedHandler struct{}

func (*DescribedHandler) Lookup(_ context.Context, req *DescribedRequest, _ *DescribedReply) error {
	_ = req.private
	return nil
}

func TestRequestFieldDescriptionsThroughDiscovery(t *testing.T) {
	reg := registry.NewMemoryRegistry()
	upstream := server.NewServer(server.Name("described"), server.Address("127.0.0.1:0"), server.Registry(reg))
	if err := upstream.Handle(upstream.NewHandler(&DescribedHandler{}, server.EndpointMetadata("DescribedHandler.Lookup", map[string]string{
		"request.description.secret": "Manual description",
	}))); err != nil {
		t.Fatal(err)
	}
	if err := upstream.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = upstream.Stop() })

	gateway, err := NewServer(Options{Registry: reg})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = gateway.Stop() })

	check := func(t *testing.T, props map[string]any, fallback string) {
		t.Helper()
		for name, want := range map[string]string{
			"user_id": "Stable account identifier",
			"Cursor":  "Opaque pagination cursor",
			"limit":   fallback,
			"Name":    "Display name",
			"secret":  "Manual description",
			"tags":    "Labels to match",
		} {
			field, ok := props[name].(map[string]any)
			if !ok {
				t.Errorf("missing property %q: %v", name, props)
				continue
			}
			if got := field["description"]; got != want {
				t.Errorf("%s description = %q, want %q", name, got, want)
			}
		}
		if len(props) != 6 {
			t.Errorf("expected exactly six exposed fields, got %v", props)
		}
		tags, _ := props["tags"].(map[string]any)
		if tags["type"] != "array" || !reflect.DeepEqual(tags["items"], map[string]any{"type": "string"}) {
			t.Errorf("tags schema = %v, want an array of strings", tags)
		}
	}

	t.Run("model", func(t *testing.T) {
		tools, err := model.DiscoverTools(reg)
		if err != nil {
			t.Fatal(err)
		}
		if len(tools) != 1 || tools[0].OriginalName != "described.DescribedHandler.Lookup" {
			t.Fatalf("unexpected tools: %+v", tools)
		}
		check(t, tools[0].Properties, "limit (int)")
	})

	t.Run("mcp", func(t *testing.T) {
		tools := gateway.GetTools()
		if len(tools) != 1 || tools[0].Name != "described.DescribedHandler.Lookup" {
			t.Fatalf("unexpected tools: %+v", tools)
		}
		props, ok := tools[0].InputSchema["properties"].(map[string]any)
		if !ok {
			t.Fatalf("unexpected schema: %+v", tools[0].InputSchema)
		}
		check(t, props, "limit field")
	})
}
