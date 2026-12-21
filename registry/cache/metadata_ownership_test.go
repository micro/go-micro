package cache

import (
	"testing"

	"go-micro.dev/v6/registry"
)

func metadataService(name string) *registry.Service {
	return &registry.Service{
		Name:     name,
		Version:  "1",
		Metadata: map[string]string{"region": "original"},
		Nodes: []*registry.Node{{
			Id:       "one",
			Address:  "localhost:9090",
			Metadata: map[string]string{"region": "original"},
		}},
		Endpoints: []*registry.Endpoint{{
			Name:     "Example.Call",
			Metadata: map[string]string{"region": "original"},
		}},
	}
}

func mutateServiceMetadata(service *registry.Service) {
	service.Metadata["region"] = "changed"
	service.Nodes[0].Metadata["region"] = "changed"
	service.Endpoints[0].Metadata["region"] = "changed"
}

func TestCacheOwnsNestedMetadata(t *testing.T) {
	const name = "test.metadata"
	for _, source := range []string{"registry", "caller", "watcher"} {
		t.Run(source, func(t *testing.T) {
			service := metadataService(name)
			mock := &mockRegistry{services: []*registry.Service{service}}
			c := New(mock).(*cache)
			defer c.Stop()
			// Isolate metadata ownership from asynchronous watcher activity.
			c.watched[name] = true
			got, err := c.GetService(name)
			if err != nil || len(got) != 1 {
				t.Fatalf("initial lookup: %v, %v", got, err)
			}

			switch source {
			case "registry":
				mutateServiceMetadata(service)
			case "caller":
				mutateServiceMetadata(got[0])
			case "watcher":
				event := metadataService(name)
				c.update(&registry.Result{Action: "update", Service: event})
				mutateServiceMetadata(event)
			}

			again, err := c.GetService(name)
			if err != nil || len(again) != 1 || len(again[0].Nodes) != 1 || len(again[0].Endpoints) != 1 {
				t.Fatalf("cached lookup: %v, %v", again, err)
			}
			for field, metadata := range map[string]map[string]string{
				"service":  again[0].Metadata,
				"node":     again[0].Nodes[0].Metadata,
				"endpoint": again[0].Endpoints[0].Metadata,
			} {
				if metadata["region"] != "original" {
					t.Errorf("%s metadata = %q, want original", field, metadata["region"])
				}
			}
			if calls := mock.getCallCount(); calls != 1 {
				t.Errorf("registry calls = %d, want 1", calls)
			}
		})
	}
}
