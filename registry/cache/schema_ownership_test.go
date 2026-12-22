package cache

import (
	"testing"

	"go-micro.dev/v6/registry"
)

func schemaService(name string) *registry.Service {
	service := metadataService(name)
	service.Endpoints[0].Request = &registry.Value{
		Name: "Request",
		Type: "object",
		Values: []*registry.Value{
			{Name: "Input", Type: "object", Values: []*registry.Value{{Name: "Text", Type: "string"}}},
		},
	}
	service.Endpoints[0].Response = &registry.Value{
		Name:   "Response",
		Type:   "object",
		Values: []*registry.Value{{Name: "Output", Type: "string"}},
	}
	return service
}

func mutateEndpointSchema(service *registry.Service) {
	endpoint := service.Endpoints[0]
	endpoint.Request.Name = "Changed"
	endpoint.Request.Values[0].Values[0].Type = "int"
	endpoint.Response.Values[0] = &registry.Value{Name: "Changed", Type: "int"}
}

func TestCacheOwnsEndpointSchemas(t *testing.T) {
	const name = "test.schema"
	for _, source := range []string{"registry", "caller", "watcher"} {
		t.Run(source, func(t *testing.T) {
			service := schemaService(name)
			mock := &mockRegistry{services: []*registry.Service{service}}
			c := New(mock).(*cache)
			defer c.Stop()
			// Isolate ownership from asynchronous watcher activity.
			c.watched[name] = true
			got, err := c.GetService(name)
			if err != nil || len(got) != 1 {
				t.Fatalf("initial lookup: %v, %v", got, err)
			}

			switch source {
			case "registry":
				mutateEndpointSchema(service)
			case "caller":
				mutateEndpointSchema(got[0])
			case "watcher":
				event := schemaService(name)
				c.update(&registry.Result{Action: "update", Service: event})
				mutateEndpointSchema(event)
			}

			again, err := c.GetService(name)
			if err != nil || len(again) != 1 || len(again[0].Endpoints) != 1 {
				t.Fatalf("cached lookup: %v, %v", again, err)
			}
			endpoint := again[0].Endpoints[0]
			if endpoint.Request.Name != "Request" {
				t.Errorf("request name = %q, want Request", endpoint.Request.Name)
			}
			if got := endpoint.Request.Values[0].Values[0].Type; got != "string" {
				t.Errorf("nested request type = %q, want string", got)
			}
			if got := endpoint.Response.Values[0].Name; got != "Output" {
				t.Errorf("response field = %q, want Output", got)
			}
			if calls := mock.getCallCount(); calls != 1 {
				t.Errorf("registry calls = %d, want 1", calls)
			}
		})
	}
}
