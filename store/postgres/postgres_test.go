//go:build integration
// +build integration

package postgres

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"go-micro.dev/v6/store"
)

type testObj struct {
	One string
	Two int64
}

func TestPostgres(t *testing.T) {
	t.Run("ReadWrite", func(t *testing.T) {
		s := NewStore(store.Nodes("postgresql://postgres@localhost:5432/?sslmode=disable"))
		base := s.(*sqlStore)
		base.dbConn.Exec("DROP SCHENA IF EXISTS micro")
		b, _ := json.Marshal(testObj{
			One: "1",
			Two: 2,
		})
		err := s.Write(&store.Record{
			Key:   "foobar/baz",
			Value: b,
			Metadata: map[string]interface{}{
				"meta1": "val1",
			},
		})
		assert.NoError(t, err)
		recs, err := s.Read("foobar/baz")
		assert.NoError(t, err)
		assert.Len(t, recs, 1)
		assert.Equal(t, "foobar/baz", recs[0].Key)
		assert.Len(t, recs[0].Metadata, 1)
		assert.Equal(t, "val1", recs[0].Metadata["meta1"])

		var tobj testObj
		assert.NoError(t, json.Unmarshal(recs[0].Value, &tobj))
		assert.Equal(t, "1", tobj.One)
		assert.Equal(t, int64(2), tobj.Two)
	})
	t.Run("Prefix", func(t *testing.T) {
		s := NewStore(store.Nodes("postgresql://postgres@localhost:5432/?sslmode=disable"))
		base := s.(*sqlStore)
		base.dbConn.Exec("DROP SCHENA IF EXISTS micro")
		b, _ := json.Marshal(testObj{
			One: "1",
			Two: 2,
		})
		err := s.Write(&store.Record{
			Key:   "foo/bar",
			Value: b,
			Metadata: map[string]interface{}{
				"meta1": "val1",
			},
		})
		assert.NoError(t, err)
		err = s.Write(&store.Record{
			Key:   "foo/baz",
			Value: b,
			Metadata: map[string]interface{}{
				"meta1": "val1",
			},
		})
		assert.NoError(t, err)
		recs, err := s.Read("foo/", store.ReadPrefix())
		assert.NoError(t, err)
		assert.Len(t, recs, 2)
		assert.Equal(t, "foo/bar", recs[0].Key)
		assert.Equal(t, "foo/baz", recs[1].Key)
	})

	t.Run("MultipleTables", func(t *testing.T) {
		s1 := NewStore(store.Nodes("postgresql://postgres@localhost:5432/?sslmode=disable"), store.Table("t1"))
		s2 := NewStore(store.Nodes("postgresql://postgres@localhost:5432/?sslmode=disable"), store.Table("t2"))
		base := s1.(*sqlStore)
		base.dbConn.Exec("DROP SCHENA IF EXISTS t1")
		base.dbConn.Exec("DROP SCHENA IF EXISTS t2")
		b1, _ := json.Marshal(testObj{
			One: "1",
			Two: 2,
		})
		err := s1.Write(&store.Record{
			Key:   "foo/bar",
			Value: b1,
		})
		assert.NoError(t, err)
		b2, _ := json.Marshal(testObj{
			One: "1",
			Two: 2,
		})
		err = s2.Write(&store.Record{
			Key:   "foo/baz",
			Value: b2,
		})
		assert.NoError(t, err)
		recs1, err := s1.List()
		assert.NoError(t, err)
		assert.Len(t, recs1, 1)
		assert.Equal(t, "foo/bar", recs1[0])

		recs2, err := s2.List()
		assert.NoError(t, err)
		assert.Len(t, recs2, 1)
		assert.Equal(t, "foo/baz", recs2[0])
	})

	t.Run("MultipleDBs", func(t *testing.T) {
		s1 := NewStore(store.Nodes("postgresql://postgres@localhost:5432/?sslmode=disable"), store.Database("d1"))
		s2 := NewStore(store.Nodes("postgresql://postgres@localhost:5432/?sslmode=disable"), store.Database("d2"))
		base := s1.(*sqlStore)
		base.dbConn.Exec("DROP DATABASE EXISTS d1")
		base.dbConn.Exec("DROP DATABASE EXISTS d2")
		b1, _ := json.Marshal(testObj{
			One: "1",
			Two: 2,
		})
		err := s1.Write(&store.Record{
			Key:   "foo/bar",
			Value: b1,
		})
		assert.NoError(t, err)
		b2, _ := json.Marshal(testObj{
			One: "1",
			Two: 2,
		})
		err = s2.Write(&store.Record{
			Key:   "foo/baz",
			Value: b2,
		})
		assert.NoError(t, err)
		recs1, err := s1.List()
		assert.NoError(t, err)
		assert.Len(t, recs1, 1)
		assert.Equal(t, "foo/bar", recs1[0])

		recs2, err := s2.List()
		assert.NoError(t, err)
		assert.Len(t, recs2, 1)
		assert.Equal(t, "foo/baz", recs2[0])
	})
}

func TestPostgresExpiredRecord(t *testing.T) {
	s := NewStore(store.Nodes("postgresql://postgres@localhost:5432/?sslmode=disable"), store.Table("expired_default"))
	db := s.(*sqlStore).dbConn

	reads := map[string]func(t *testing.T, database, table, key string){
		"Read": func(t *testing.T, database, table, key string) {
			_, err := s.Read(key, store.ReadFrom(database, table))
			assert.ErrorIs(t, err, store.ErrNotFound)
		},
		"ReadPrefix": func(t *testing.T, database, table, key string) {
			recs, err := s.Read(key, store.ReadFrom(database, table), store.ReadPrefix())
			assert.NoError(t, err)
			assert.Empty(t, recs)
		},
		"List": func(t *testing.T, database, table, key string) {
			keys, err := s.List(store.ListFrom(database, table), store.ListPrefix(key))
			assert.NoError(t, err)
			assert.Empty(t, keys)
		},
	}

	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			count := func(where string) int {
				var n int
				assert.NoError(t, db.QueryRow("SELECT count(*) FROM "+where+" WHERE key = $1", name).Scan(&n))
				return n
			}

			// the same key is live in the default table and expired in the one being read
			assert.NoError(t, s.Write(&store.Record{Key: name, Value: []byte("live")}))
			assert.NoError(t, s.Write(&store.Record{Key: name, Value: []byte("old"), Expiry: -time.Minute}, store.WriteTo("other", "expired")))

			read(t, "other", "expired", name)
			assert.Eventually(t, func() bool { return count("other.expired") == 0 }, 5*time.Second, 20*time.Millisecond,
				"the expired record should be deleted from the table it was read from")
			assert.Equal(t, 1, count("micro.expired_default"), "the record in the default table should be kept")
		})

		t.Run(name+"ThenRenewed", func(t *testing.T) {
			assert.NoError(t, s.Write(&store.Record{Key: name, Value: []byte("old"), Expiry: -time.Minute}))

			// renew the record in a transaction that commits after the read has seen the expired one
			tx, err := db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			_, err = tx.Exec(`INSERT INTO micro.expired_default(key, value, metadata, expiry) VALUES ($1, 'new', '{}', now() + interval '1 hour')
				ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, expiry = EXCLUDED.expiry`, name)
			assert.NoError(t, err)

			read(t, "", "", name)
			assert.NoError(t, tx.Commit())

			assert.Never(t, func() bool {
				recs, err := s.Read(name)
				return err != nil || len(recs) != 1
			}, 500*time.Millisecond, 20*time.Millisecond, "the renewed record should be kept")
		})
	}
}
