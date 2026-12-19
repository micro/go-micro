package store

import (
	"errors"
	"reflect"
	"testing"

	bolt "go.etcd.io/bbolt"
)

func TestFileStoreReadTransactionErrors(t *testing.T) {
	s := newTestFileStore(t).(*fileStore)
	if err := s.Write(&Record{Key: "key", Value: []byte("value")}); err != nil {
		t.Fatal(err)
	}
	fd, err := s.getDB("", "")
	if err != nil {
		t.Fatal(err)
	}
	// Keep the handle cached, but close the underlying database to
	// deterministically exercise the transaction error path.
	if err := fd.db.Close(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		opts []ReadOption
	}{
		{"exact", nil},
		{"prefix", []ReadOption{ReadPrefix()}},
		{"suffix", []ReadOption{ReadSuffix()}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := s.Read("key", tc.opts...)
			if !errors.Is(err, bolt.ErrDatabaseNotOpen) || len(got) != 0 {
				t.Errorf("Read = %v, %v; want database-not-open error", got, err)
			}
		})
	}
	if got, err := s.List(); !errors.Is(err, bolt.ErrDatabaseNotOpen) || len(got) != 0 {
		t.Errorf("List = %v, %v; want database-not-open error", got, err)
	}
}

func TestFileStoreCorruptRecordScan(t *testing.T) {
	s := newTestFileStore(t).(*fileStore)
	for _, key := range []string{"item-a", "item-z"} {
		if err := s.Write(&Record{Key: key, Value: []byte("value")}); err != nil {
			t.Fatal(err)
		}
	}
	fd, err := s.getDB("", "")
	if err != nil {
		t.Fatal(err)
	}
	// Simulate an invalid persisted record (e.g. from an earlier version).
	if err := fd.db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte(dataBucket)).Put([]byte("item-m"), []byte("{"))
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Read("item-m"); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("exact corrupt read error = %v; want decoding error", err)
	}
	if got, err := s.List(ListPrefix("item-")); err == nil || len(got) != 0 {
		t.Errorf("List = %v, %v; want decoding error, not a partial successful list", got, err)
	}
	if got, err := s.Read("item-", ReadPrefix()); err == nil || len(got) != 0 {
		t.Errorf("prefix Read = %v, %v; want decoding error, not partial success", got, err)
	}
	if err := s.Delete("item-m"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.List(); err != nil || !reflect.DeepEqual(got, []string{"item-a", "item-z"}) {
		t.Errorf("List after deleting corrupt record = %v, %v", got, err)
	}
}
