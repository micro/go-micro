package store

import (
	"reflect"
	"sort"
	"testing"
)

// Store keys are opaque strings, not filesystem paths. The memory backend
// must neither collapse different keys nor change a record's original key.
func TestMemoryStoreOpaqueKeys(t *testing.T) {
	s := NewMemoryStore()
	t.Cleanup(func() { _ = s.Close() })

	keys := []string{"b", "a/../b", "a//b", "a/b", "a/./b"}
	for _, key := range keys {
		if err := s.Write(&Record{Key: key, Value: []byte(key)}); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range keys {
		records, err := s.Read(key)
		if err != nil || len(records) != 1 || records[0].Key != key || string(records[0].Value) != key {
			t.Errorf("Read(%q) = %+v, %v; want original key and value", key, records, err)
		}
	}
	got, err := s.List()
	sort.Strings(got)
	sort.Strings(keys)
	if err != nil || !reflect.DeepEqual(got, keys) {
		t.Errorf("List() = %q, %v; want %q", got, err, keys)
	}
	records, err := s.Read("a/", ReadPrefix(), ReadLimit(10))
	var gotKeys []string
	for _, record := range records {
		gotKeys = append(gotKeys, record.Key)
	}
	wantKeys := []string{"a/../b", "a/./b", "a//b", "a/b"}
	if err != nil || !reflect.DeepEqual(gotKeys, wantKeys) {
		t.Errorf("prefix Read = %q, %v; want %q", gotKeys, err, wantKeys)
	}
	if err := s.Delete("a/../b"); err != nil {
		t.Fatal(err)
	}
	records, err = s.Read("b")
	if err != nil || len(records) != 1 || records[0].Key != "b" || string(records[0].Value) != "b" {
		t.Errorf("deleting distinct key affected b: %+v, %v", records, err)
	}
}

// A record key resembling a relative path must not address another table.
func TestMemoryStoreTableIsolation(t *testing.T) {
	s := NewMemoryStore()
	t.Cleanup(func() { _ = s.Close() })

	if err := s.Write(&Record{Key: "secret", Value: []byte("original")}, WriteTo("db", "other")); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(&Record{Key: "../other/secret", Value: []byte("distinct")}, WriteTo("db", "mine")); err != nil {
		t.Fatal(err)
	}
	records, err := s.Read("secret", ReadFrom("db", "other"))
	if err != nil || len(records) != 1 || records[0].Key != "secret" || string(records[0].Value) != "original" {
		t.Errorf("write in mine changed other: %+v, %v", records, err)
	}
	got, err := s.List(ListFrom("db", "mine"))
	if err != nil || !reflect.DeepEqual(got, []string{"../other/secret"}) {
		t.Errorf("List(mine) = %q, %v; want original key", got, err)
	}
	if err := s.Delete("../other/secret", DeleteFrom("db", "mine")); err != nil {
		t.Fatal(err)
	}
	records, err = s.Read("secret", ReadFrom("db", "other"))
	if err != nil || len(records) != 1 || string(records[0].Value) != "original" {
		t.Errorf("delete in mine affected other: %+v, %v", records, err)
	}
}

// Composite namespace components must have unambiguous boundaries.
func TestMemoryStoreNamespaceBoundaries(t *testing.T) {
	s := NewMemoryStore()
	t.Cleanup(func() { _ = s.Close() })

	if err := s.Write(&Record{Key: "key", Value: []byte("first")}, WriteTo("a/b", "c")); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(&Record{Key: "key", Value: []byte("second")}, WriteTo("a", "b/c")); err != nil {
		t.Fatal(err)
	}
	records, err := s.Read("key", ReadFrom("a/b", "c"))
	if err != nil || len(records) != 1 || string(records[0].Value) != "first" {
		t.Errorf("namespace collision: %+v, %v", records, err)
	}
}
