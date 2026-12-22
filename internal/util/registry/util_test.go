package registry

import (
	"os"
	"testing"

	"go-micro.dev/v6/registry"
)

func TestRemove(t *testing.T) {
	services := []*registry.Service{
		{
			Name:    "foo",
			Version: "1.0.0",
			Nodes: []*registry.Node{
				{
					Id:      "foo-123",
					Address: "localhost:9999",
				},
			},
		},
		{
			Name:    "foo",
			Version: "1.0.0",
			Nodes: []*registry.Node{
				{
					Id:      "foo-123",
					Address: "localhost:6666",
				},
			},
		},
	}

	servs := Remove([]*registry.Service{services[0]}, []*registry.Service{services[1]})
	if i := len(servs); i > 0 {
		t.Errorf("Expected 0 nodes, got %d: %+v", i, servs)
	}
	if len(os.Getenv("IN_TRAVIS_CI")) == 0 {
		t.Logf("Services %+v", servs)
	}
}

func TestRemoveNodes(t *testing.T) {
	services := []*registry.Service{
		{
			Name:    "foo",
			Version: "1.0.0",
			Nodes: []*registry.Node{
				{
					Id:      "foo-123",
					Address: "localhost:9999",
				},
				{
					Id:      "foo-321",
					Address: "localhost:6666",
				},
			},
		},
		{
			Name:    "foo",
			Version: "1.0.0",
			Nodes: []*registry.Node{
				{
					Id:      "foo-123",
					Address: "localhost:6666",
				},
			},
		},
	}

	nodes := delNodes(services[0].Nodes, services[1].Nodes)
	if i := len(nodes); i != 1 {
		t.Errorf("Expected only 1 node, got %d: %+v", i, nodes)
	}
	if len(os.Getenv("IN_TRAVIS_CI")) == 0 {
		t.Logf("Nodes %+v", nodes)
	}
}

func TestCopyServiceMetadata(t *testing.T) {
	for _, tc := range []struct {
		name     string
		metadata map[string]string
	}{
		{name: "nil"},
		{name: "empty", metadata: map[string]string{}},
		{name: "populated", metadata: map[string]string{"region": "original"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &registry.Service{
				Metadata:  tc.metadata,
				Nodes:     []*registry.Node{{Metadata: tc.metadata}},
				Endpoints: []*registry.Endpoint{{Metadata: tc.metadata}},
			}
			copied := CopyService(service)
			for field, metadata := range map[string]map[string]string{
				"service":  copied.Metadata,
				"node":     copied.Nodes[0].Metadata,
				"endpoint": copied.Endpoints[0].Metadata,
			} {
				if (metadata == nil) != (tc.metadata == nil) || len(metadata) != len(tc.metadata) {
					t.Errorf("%s metadata = %#v, want %#v", field, metadata, tc.metadata)
					continue
				}
				if metadata == nil {
					continue
				}
				for key, value := range tc.metadata {
					if metadata[key] != value {
						t.Errorf("%s metadata[%q] = %q, want %q", field, key, metadata[key], value)
					}
				}
				metadata["added"] = field
				if _, ok := tc.metadata["added"]; ok {
					t.Errorf("%s copy mutated original metadata", field)
				}
			}
		})
	}
}

func TestCopyServiceSchemaGraph(t *testing.T) {
	shared := &registry.Value{Name: "Shared", Values: []*registry.Value{}}
	root := &registry.Value{Name: "Root", Type: "object"}
	root.Values = []*registry.Value{shared, nil, root, shared}
	service := &registry.Service{
		Endpoints: []*registry.Endpoint{
			{Request: root, Response: shared},
			{Request: shared},
			{Response: &registry.Value{Name: "Leaf"}},
		},
	}
	copied := CopyService(service)
	request := copied.Endpoints[0].Request
	response := copied.Endpoints[0].Response
	if request == root || response == shared {
		t.Fatal("schema copy retained original pointers")
	}
	if request.Name != root.Name || request.Type != root.Type || len(request.Values) != 4 {
		t.Fatal("schema copy lost root fields")
	}
	if request.Values[0] != response || request.Values[3] != response || copied.Endpoints[1].Request != response {
		t.Error("schema copy lost shared references")
	}
	if request.Values[2] != request {
		t.Error("schema copy lost cyclic reference")
	}
	if request.Values[1] != nil || copied.Endpoints[1].Response != nil || copied.Endpoints[2].Request != nil {
		t.Error("schema copy lost nil values")
	}
	if response.Values == nil || len(response.Values) != 0 || copied.Endpoints[2].Response.Values != nil {
		t.Error("schema copy lost nil/empty slice distinction")
	}
	request.Values[0] = nil
	response.Name = "Changed"
	if root.Values[0] != shared || shared.Name != "Shared" {
		t.Error("schema copy mutated original graph")
	}
	again := CopyService(service)
	if again.Endpoints[0].Request == request || again.Endpoints[0].Response == response {
		t.Error("separate copies share schema pointers")
	}
}
