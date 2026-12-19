package store

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func TestFileStoreRejectsUnserializableMetadata(t *testing.T) {
	s := newTestFileStore(t)
	for _, tc := range []struct {
		name string
		opts []WriteOption
	}{
		{name: "default"},
		{name: "explicit_scope", opts: []WriteOption{WriteTo(DefaultDatabase, DefaultTable)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key := tc.name + "-existing"
			original := &Record{Key: key, Value: []byte("original"), Metadata: map[string]interface{}{"source": "valid"}}
			if err := s.Write(original, tc.opts...); err != nil {
				t.Fatal(err)
			}
			bad := &Record{Key: key, Value: []byte("replacement"), Metadata: map[string]interface{}{"unsupported": make(chan int)}}
			var unsupported *json.UnsupportedTypeError
			if err := s.Write(bad, tc.opts...); !errors.As(err, &unsupported) {
				t.Errorf("invalid overwrite error = %v, want json.UnsupportedTypeError", err)
			}
			got, err := s.Read(key)
			if err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], original) {
				t.Errorf("original record not preserved: %v, %v", got, err)
			}

			bad.Key = tc.name + "-new"
			if err := s.Write(bad, tc.opts...); !errors.As(err, &unsupported) {
				t.Errorf("invalid insert error = %v, want json.UnsupportedTypeError", err)
			}
			if _, err := s.Read(bad.Key); !errors.Is(err, ErrNotFound) {
				t.Errorf("invalid insert left a record: %v", err)
			}
			keys, err := s.List(ListPrefix(tc.name))
			if err != nil || !reflect.DeepEqual(keys, []string{key}) {
				t.Errorf("list after invalid writes = %v, %v; want [%s]", keys, err, key)
			}
		})
	}
}
