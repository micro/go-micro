package store

import (
	"errors"
	"testing"
	"time"
)

// Negative durations and past absolute expiries denote already-expired
// records, not permanent cache entries. An expired overwrite must also
// make the previous value inaccessible.
func TestStoreExpiredWrites(t *testing.T) {
	stores := []struct {
		name string
		new  func(t *testing.T) Store
	}{
		{"file", func(t *testing.T) Store { return newTestFileStore(t) }},
		{"memory", func(t *testing.T) Store {
			s := NewMemoryStore()
			t.Cleanup(func() { _ = s.Close() })
			return s
		}},
	}
	for _, backend := range stores {
		t.Run(backend.name, func(t *testing.T) {
			s := backend.new(t)
			cases := []struct {
				name   string
				expiry time.Duration
				opts   []WriteOption
			}{
				{name: "record", expiry: -time.Second},
				{name: "ttl", opts: []WriteOption{WriteTTL(-time.Second)}},
				{name: "absolute", opts: []WriteOption{WriteExpiry(time.Now().Add(-time.Hour))}},
				{name: "ttl-precedence", opts: []WriteOption{WriteExpiry(time.Now().Add(time.Hour)), WriteTTL(-time.Nanosecond)}},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					key := "expired-" + tc.name
					if err := s.Write(&Record{Key: key, Value: []byte("old")}); err != nil {
						t.Fatal(err)
					}
					if err := s.Write(&Record{Key: key, Value: []byte("new"), Expiry: tc.expiry}, tc.opts...); err != nil {
						t.Fatal(err)
					}
					if records, err := s.Read(key); !errors.Is(err, ErrNotFound) || len(records) != 0 {
						t.Errorf("Read expired record = %v, %v; want not found", records, err)
					}
					if records, err := s.Read(key, ReadPrefix()); err != nil || len(records) != 0 {
						t.Errorf("Read expired prefix = %v, %v; want empty", records, err)
					}
					if keys, err := s.List(ListPrefix(key)); err != nil || len(keys) != 0 {
						t.Errorf("List expired prefix = %v, %v; want empty", keys, err)
					}
					if err := s.Write(&Record{Key: key, Value: []byte("live")}); err != nil {
						t.Fatal(err)
					}
					records, err := s.Read(key)
					if err != nil || len(records) != 1 || string(records[0].Value) != "live" || records[0].Expiry != 0 {
						t.Errorf("Read permanent replacement = %v, %v; want live value without expiry", records, err)
					}
				})
			}
		})
	}
}
