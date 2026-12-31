package metadata

import (
	"context"
	"reflect"
	"testing"
)

func TestGetAllocs(t *testing.T) {
	ctx := NewContext(context.Background(), Metadata{"Micro-Id": "123"})
	allocs := testing.AllocsPerRun(100, func() {
		if id, ok := Get(ctx, "Micro-Id"); !ok || id != "123" {
			t.Fatalf("Get returned %q, %v", id, ok)
		}
	})
	if allocs != 0 {
		t.Errorf("Get allocated %v times, want 0", allocs)
	}
}

func TestMetadataSet(t *testing.T) {
	ctx := Set(context.TODO(), "Key", "val")

	val, ok := Get(ctx, "Key")
	if !ok {
		t.Fatal("key Key not found")
	}
	if val != "val" {
		t.Errorf("key Key with value val != %v", val)
	}
}

func TestMetadataGetLowerCase(t *testing.T) {
	// the gRPC server stores incoming keys in lower case
	md := Metadata{
		"micro-trace-id": "abc",
	}

	if val, ok := md.Get("Micro-Trace-Id"); !ok || val != "abc" {
		t.Fatalf("Metadata.Get(Micro-Trace-Id) = %q, %v; want abc, true", val, ok)
	}

	ctx := NewContext(context.TODO(), md)
	if val, ok := Get(ctx, "Micro-Trace-Id"); !ok || val != "abc" {
		t.Fatalf("Get(ctx, Micro-Trace-Id) = %q, %v; want abc, true", val, ok)
	}

	md.Delete("Micro-Trace-Id")
	if _, ok := md["micro-trace-id"]; ok {
		t.Fatal("key micro-trace-id not deleted")
	}
}

func TestMetadataDelete(t *testing.T) {
	md := Metadata{
		"Foo": "bar",
		"Baz": "empty",
	}

	ctx := NewContext(context.TODO(), md)
	ctx = Delete(ctx, "Baz")

	emd, ok := FromContext(ctx)
	if !ok {
		t.Fatal("key Key not found")
	}

	_, ok = emd["Baz"]
	if ok {
		t.Fatal("key Baz not deleted")
	}
}

func TestMetadataCopy(t *testing.T) {
	md := Metadata{
		"Foo": "bar",
		"bar": "baz",
	}

	cp := Copy(md)

	for k, v := range md {
		if cv := cp[k]; cv != v {
			t.Fatalf("Got %s:%s for %s:%s", k, cv, k, v)
		}
	}
}

func TestDeleteContextKeyVariants(t *testing.T) {
	for _, tt := range []struct{ stored, key string }{
		{"micro-trace-id", "Micro-Trace-Id"},
		{"Micro-Trace-Id", "micro-trace-id"},
	} {
		t.Run(tt.stored, func(t *testing.T) {
			parent := NewContext(context.Background(), Metadata{tt.stored: "abc", "other": "keep"})
			child := Delete(parent, tt.key)

			if val, ok := Get(child, tt.key); ok {
				t.Errorf("Get after Delete(%q) returned %q", tt.key, val)
			}
			if val, ok := Get(parent, tt.key); !ok || val != "abc" {
				t.Errorf("parent Get(%q) = %q, %v, want abc, true", tt.key, val, ok)
			}
			if val, ok := Get(child, "other"); !ok || val != "keep" {
				t.Errorf("unrelated key = %q, %v, want keep, true", val, ok)
			}
		})
	}
}

func TestMetadataContext(t *testing.T) {
	md := Metadata{
		"Foo": "bar",
	}

	ctx := NewContext(context.TODO(), md)

	emd, ok := FromContext(ctx)
	if !ok {
		t.Errorf("Unexpected error retrieving metadata, got %t", ok)
	}

	if emd["Foo"] != md["Foo"] {
		t.Errorf("Expected key: %s val: %s, got key: %s val: %s", "Foo", md["Foo"], "Foo", emd["Foo"])
	}

	if i := len(emd); i != 1 {
		t.Errorf("Expected metadata length 1 got %d", i)
	}
}

func TestMergeContext(t *testing.T) {
	type args struct {
		existing  Metadata
		append    Metadata
		overwrite bool
	}
	tests := []struct {
		name string
		args args
		want Metadata
	}{
		{
			name: "matching key, overwrite false",
			args: args{
				existing:  Metadata{"Foo": "bar", "Sumo": "demo"},
				append:    Metadata{"Sumo": "demo2"},
				overwrite: false,
			},
			want: Metadata{"Foo": "bar", "Sumo": "demo"},
		},
		{
			name: "matching key, overwrite true",
			args: args{
				existing:  Metadata{"Foo": "bar", "Sumo": "demo"},
				append:    Metadata{"Sumo": "demo2"},
				overwrite: true,
			},
			want: Metadata{"Foo": "bar", "Sumo": "demo2"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, _ := FromContext(MergeContext(NewContext(context.TODO(), tt.args.existing), tt.args.append, tt.args.overwrite)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("MergeContext() = %v, want %v", got, tt.want)
			}
		})
	}
}
