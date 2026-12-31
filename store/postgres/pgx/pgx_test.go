//go:build integration
// +build integration

package pgx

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

func TestPostgresReads(t *testing.T) {
	s := NewStore(store.Nodes("postgresql://postgres@localhost:5432/?sslmode=disable"), store.Table("reads"))
	db, _, err := s.(*sqlStore).db("", "")
	if err != nil {
		t.Fatal(err)
	}

	write := func(t *testing.T, records ...*store.Record) {
		t.Helper()
		_, err := db.Exec(t.Context(), "TRUNCATE micro.reads")
		assert.NoError(t, err)
		for _, r := range records {
			assert.NoError(t, s.Write(r))
		}
	}
	keys := func(records []*store.Record) []string {
		var out []string
		for _, r := range records {
			out = append(out, r.Key)
		}
		return out
	}

	t.Run("Expiry", func(t *testing.T) {
		write(t,
			&store.Record{Key: "a/expired", Value: []byte("1"), Expiry: -time.Minute},
			&store.Record{Key: "a/live", Value: []byte("2"), Expiry: time.Hour},
			&store.Record{Key: "a/permanent", Value: []byte("3")},
		)

		recs, err := s.Read("a/live")
		assert.NoError(t, err)
		if assert.Len(t, recs, 1) {
			assert.Equal(t, []byte("2"), recs[0].Value)
			assert.InDelta(t, time.Hour, recs[0].Expiry, float64(time.Minute))
		}

		_, err = s.Read("a/expired")
		assert.ErrorIs(t, err, store.ErrNotFound)

		listed, err := s.List()
		assert.NoError(t, err)
		assert.Equal(t, []string{"a/live", "a/permanent"}, listed)

		recs, err = s.Read("a/", store.ReadPrefix())
		assert.NoError(t, err)
		assert.Equal(t, []string{"a/live", "a/permanent"}, keys(recs))
	})

	t.Run("MissingKey", func(t *testing.T) {
		write(t)
		_, err := s.Read("missing")
		assert.ErrorIs(t, err, store.ErrNotFound)

		recs, err := s.Read("missing", store.ReadPrefix())
		assert.NoError(t, err)
		assert.Empty(t, recs)
	})

	t.Run("PrefixSuffixAndPaging", func(t *testing.T) {
		write(t,
			&store.Record{Key: "a/1", Value: []byte("a1"), Metadata: map[string]interface{}{"m": "v"}},
			&store.Record{Key: "a/2", Value: []byte("a2")},
			&store.Record{Key: "a/3", Value: []byte("a3")},
			&store.Record{Key: "b/1", Value: []byte("b1")},
		)

		recs, err := s.Read("a/", store.ReadPrefix())
		assert.NoError(t, err)
		if assert.Equal(t, []string{"a/1", "a/2", "a/3"}, keys(recs)) {
			assert.Equal(t, []byte("a1"), recs[0].Value)
			assert.Equal(t, "v", recs[0].Metadata["m"])
		}

		recs, err = s.Read("/1", store.ReadSuffix())
		assert.NoError(t, err)
		assert.Equal(t, []string{"a/1", "b/1"}, keys(recs))

		recs, err = s.Read("a/", store.ReadPrefix(), store.ReadLimit(1), store.ReadOffset(1))
		assert.NoError(t, err)
		assert.Equal(t, []string{"a/2"}, keys(recs))
	})

	t.Run("LikeWildcardsAreLiteral", func(t *testing.T) {
		write(t,
			&store.Record{Key: "user_1/x", Value: []byte("1")},
			&store.Record{Key: "userA1/x", Value: []byte("2")},
			&store.Record{Key: "50%/y", Value: []byte("3")},
			&store.Record{Key: "500/y", Value: []byte("4")},
			&store.Record{Key: `c:\dir`, Value: []byte("5")},
		)

		for _, prefix := range []string{"user_1", "50%", `c:\`} {
			recs, err := s.Read(prefix, store.ReadPrefix())
			assert.NoError(t, err)
			assert.Len(t, recs, 1, prefix)

			listed, err := s.List(store.ListPrefix(prefix))
			assert.NoError(t, err)
			assert.Len(t, listed, 1, prefix)
		}

		listed, err := s.List(store.ListSuffix("_1/x"))
		assert.NoError(t, err)
		assert.Equal(t, []string{"user_1/x"}, listed)
	})

	t.Run("QueryFailsMidway", func(t *testing.T) {
		write(t, &store.Record{Key: "a/1", Value: []byte("1")})
		// the second row divides by zero
		rows, err := db.Query(t.Context(),
			"SELECT key, value, metadata, expiry FROM micro.reads, generate_series(1, 2) g WHERE 1 / (2 - g) = 1")
		assert.NoError(t, err)
		_, err = s.(*sqlStore).rowsToRecords(rows)
		assert.ErrorContains(t, err, "division by zero")
	})
}
