package cache

import (
	"testing"

	"go-micro.dev/v6/registry"
)

func TestCacheOwnsRegistryLookupSnapshot(t *testing.T) {
	const name = "test.ownership"
	service := &registry.Service{
		Name: name, Version: "1",
		Nodes: []*registry.Node{{Id: "one", Address: "original"}},
	}
	mock := &mockRegistry{services: []*registry.Service{service}}
	c := New(mock).(*cache)
	defer c.Stop()
	// No background watcher: exercise the lookup publication boundary alone.
	c.watched[name] = true

	if _, err := c.GetService(name); err != nil {
		t.Fatal(err)
	}
	// A backend may reuse its own service objects between calls.
	service.Nodes[0].Address = "changed"
	got, err := c.GetService(name)
	if err != nil || len(got) != 1 || len(got[0].Nodes) != 1 {
		t.Fatalf("cached lookup: %v, %v", got, err)
	}
	if got[0].Nodes[0].Address != "original" {
		t.Errorf("cached address = %q, want original", got[0].Nodes[0].Address)
	}
	if calls := mock.getCallCount(); calls != 1 {
		t.Errorf("registry calls = %d, want 1", calls)
	}
}

func TestCacheOwnsWatcherSnapshot(t *testing.T) {
	const name = "test.ownership"
	mock := &mockRegistry{services: []*registry.Service{{
		Name: name, Version: "1",
		Nodes: []*registry.Node{{Id: "one", Address: "original"}},
	}}}
	c := New(mock).(*cache)
	defer c.Stop()
	c.watched[name] = true

	if _, err := c.GetService(name); err != nil {
		t.Fatal(err)
	}
	event := &registry.Result{
		Action: "update",
		Service: &registry.Service{
			Name: name, Version: "1",
			Nodes: []*registry.Node{{Id: "two", Address: "new"}},
		},
	}
	c.update(event)
	if len(event.Service.Nodes) != 1 {
		t.Errorf("cache modified input event: got %d nodes, want 1", len(event.Service.Nodes))
	}
	// A later watcher-side change must not silently alter the cached service.
	event.Service.Nodes[0].Address = "changed"
	got, err := c.GetService(name)
	if err != nil || len(got) != 1 || len(got[0].Nodes) != 2 {
		t.Fatalf("cached lookup: %v, %v", got, err)
	}
	for _, node := range got[0].Nodes {
		if node.Id == "two" && node.Address != "new" {
			t.Errorf("cached watcher address = %q, want new", node.Address)
		}
	}
	if calls := mock.getCallCount(); calls != 1 {
		t.Errorf("registry calls = %d, want 1", calls)
	}
}

func TestCacheOwnsWatcherNewVersion(t *testing.T) {
	const name = "test.ownership"
	mock := &mockRegistry{services: []*registry.Service{{
		Name: name, Version: "1",
		Nodes: []*registry.Node{{Id: "one", Address: "original"}},
	}}}
	c := New(mock).(*cache)
	defer c.Stop()
	c.watched[name] = true

	if _, err := c.GetService(name); err != nil {
		t.Fatal(err)
	}
	event := &registry.Result{
		Action: "create",
		Service: &registry.Service{
			Name: name, Version: "2",
			Nodes: []*registry.Node{{Id: "two", Address: "new"}},
		},
	}
	c.update(event)
	event.Service.Version = "changed"
	event.Service.Nodes[0].Address = "changed"

	got, err := c.GetService(name)
	if err != nil || len(got) != 2 {
		t.Fatalf("cached lookup: %v, %v", got, err)
	}
	if got[1].Version != "2" || len(got[1].Nodes) != 1 || got[1].Nodes[0].Address != "new" {
		t.Fatalf("unexpected new version: %+v", got[1])
	}
	// A caller must not mutate the cache-owned objects either.
	got[1].Nodes[0].Address = "caller"
	again, err := c.GetService(name)
	if err != nil || len(again) != 2 || len(again[1].Nodes) != 1 {
		t.Fatalf("cached lookup: %v, %v", again, err)
	}
	if again[1].Nodes[0].Address != "new" {
		t.Errorf("cached address = %q, want new", again[1].Nodes[0].Address)
	}
	if calls := mock.getCallCount(); calls != 1 {
		t.Errorf("registry calls = %d, want 1", calls)
	}
}
