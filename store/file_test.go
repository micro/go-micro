package store

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/davecgh/go-spew/spew"
	"github.com/kr/pretty"
)

func newTestFileStore(t *testing.T, opts ...Option) Store {
	t.Helper()
	opts = append(opts, DirOption(t.TempDir()))
	s := NewStore(opts...)
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("failed to close file store: %v", err)
		}
	})
	return s
}

func TestFileStoreReInit(t *testing.T) {
	s := newTestFileStore(t, Table("aaa"))
	s.Init(Table("bbb"))
	if s.Options().Table != "bbb" {
		t.Error("Init didn't reinitialise the store")
	}
}

func TestFileStoreBasic(t *testing.T) {
	s := newTestFileStore(t)
	fileTest(s, t)
}

func TestFileStoreTable(t *testing.T) {
	s := newTestFileStore(t, Table("testTable"))
	fileTest(s, t)
}

func TestFileStoreDatabase(t *testing.T) {
	s := newTestFileStore(t, Database("testdb"))
	fileTest(s, t)
}

func TestFileStoreDatabaseTable(t *testing.T) {
	s := newTestFileStore(t, Table("testTable"), Database("testdb"))
	fileTest(s, t)
}

func fileTest(s Store, t *testing.T) {
	if len(os.Getenv("IN_TRAVIS_CI")) == 0 {
		t.Logf("Options %s %v\n", s.String(), s.Options())
	}
	// Read and Write an expiring Record
	if err := s.Write(&Record{
		Key:    "Hello",
		Value:  []byte("World"),
		Expiry: time.Second, // wide window: bbolt fsync + -race/-cover reads on a loaded runner can exceed 150ms
	}); err != nil {
		t.Error(err)
	}

	if r, err := s.Read("Hello"); err != nil {
		t.Fatal(err)
	} else {
		if len(r) != 1 {
			t.Error("Read returned multiple records")
		}
		if r[0].Key != "Hello" {
			t.Errorf("Expected %s, got %s", "Hello", r[0].Key)
		}
		if string(r[0].Value) != "World" {
			t.Errorf("Expected %s, got %s", "World", r[0].Value)
		}
	}

	// wait for expiry
	time.Sleep(time.Second * 2)

	if _, err := s.Read("Hello"); err != ErrNotFound {
		t.Errorf("Expected %# v, got %# v", ErrNotFound, err)
	}

	// Write 3 records with various expiry and get with Table
	records := []*Record{
		{
			Key:   "foo",
			Value: []byte("foofoo"),
		},
		{
			Key:    "foobar",
			Value:  []byte("foobarfoobar"),
			Expiry: time.Second, // wide window: CI I/O under -race can exceed a 100ms expiry before the read below
		},
	}

	for _, r := range records {
		if err := s.Write(r); err != nil {
			t.Errorf("Couldn't write k: %s, v: %# v (%s)", r.Key, pretty.Formatter(r.Value), err)
		}
	}

	if results, err := s.Read("foo", ReadPrefix()); err != nil {
		t.Errorf("Couldn't read all \"foo\" keys, got %# v (%s)", spew.Sdump(results), err)
	} else {
		if len(results) != 2 {
			t.Errorf("Expected 2 items, got %d", len(results))
			// t.Logf("Table test: %v\n", spew.Sdump(results))
		}
	}

	// wait for the expiry (must exceed the 1s Expiry above, with margin for slow CI)
	time.Sleep(time.Second * 2)

	if results, err := s.Read("foo", ReadPrefix()); err != nil {
		t.Errorf("Couldn't read all \"foo\" keys, got %# v (%s)", spew.Sdump(results), err)
	} else if len(results) != 1 {
		t.Errorf("Expected 1 item, got %d", len(results))
		// t.Logf("Table test: %v\n", spew.Sdump(results))
	}

	if err := s.Delete("foo"); err != nil {
		t.Errorf("Delete failed (%v)", err)
	}

	if results, err := s.Read("foo"); err != ErrNotFound {
		t.Errorf("Expected read failure read all \"foo\" keys, got %# v (%s)", spew.Sdump(results), err)
	} else {
		if len(results) != 0 {
			t.Errorf("Expected 0 items, got %d (%# v)", len(results), spew.Sdump(results))
		}
	}

	// Write records with suffix matches and an already-expired record. Avoid
	// wall-clock boundary sleeps here: under -race/-cover, sleeping exactly the
	// TTL made this assertion flaky on slower CI runners.
	records = []*Record{
		{
			Key:   "foo",
			Value: []byte("foofoo"),
		},
		{
			Key:    "barfoo",
			Value:  []byte("barfoobarfoo"),
			Expiry: -time.Second,
		},
		{
			Key:   "bazbarfoo",
			Value: []byte("bazbarfoobazbarfoo"),
		},
	}
	for _, r := range records {
		if err := s.Write(r); err != nil {
			t.Errorf("Couldn't write k: %s, v: %# v (%s)", r.Key, pretty.Formatter(r.Value), err)
		}
	}
	if results, err := s.Read("foo", ReadSuffix()); err != nil {
		t.Errorf("Couldn't read all \"foo\" keys, got %# v (%s)", spew.Sdump(results), err)
	} else if len(results) != 2 {
		t.Errorf("Expected 2 unexpired suffix items, got %d (%# v)", len(results), spew.Sdump(results))
	}
	if err := s.Delete("bazbarfoo"); err != nil {
		t.Errorf("Delete failed (%v)", err)
	}
	if results, err := s.Read("foo", ReadSuffix()); err != nil {
		t.Errorf("Couldn't read all \"foo\" keys, got %# v (%s)", spew.Sdump(results), err)
	} else if len(results) != 1 {
		t.Errorf("Expected 1 unexpired suffix item, got %d (%# v)", len(results), spew.Sdump(results))
	}
	if err := s.Delete("foo"); err != nil {
		t.Errorf("Delete failed (%v)", err)
	}
	if results, err := s.Read("foo", ReadSuffix()); err != nil {
		t.Errorf("Couldn't read all \"foo\" keys, got %# v (%s)", spew.Sdump(results), err)
	} else if len(results) != 0 {
		t.Errorf("Expected 0 items, got %d (%# v)", len(results), spew.Sdump(results))
	}

	// Test Table, Suffix and WriteOptions
	if err := s.Write(&Record{
		Key:   "foofoobarbar",
		Value: []byte("something"),
	}, WriteTTL(time.Second)); err != nil {
		t.Error(err)
	}
	if err := s.Write(&Record{
		Key:   "foofoo",
		Value: []byte("something"),
	}, WriteExpiry(time.Now().Add(time.Second))); err != nil {
		t.Error(err)
	}
	if err := s.Write(&Record{
		Key:   "barbar",
		Value: []byte("something"),
		// TTL has higher precedence than expiry
	}, WriteExpiry(time.Now().Add(time.Hour)), WriteTTL(time.Second)); err != nil {
		t.Error(err)
	}

	if results, err := s.Read("foo", ReadPrefix(), ReadSuffix()); err != nil {
		t.Error(err)
	} else {
		if len(results) != 1 {
			t.Errorf("Expected 1 results, got %d: %# v", len(results), spew.Sdump(results))
		}
	}

	time.Sleep(time.Second * 2) // exceed the 1s TTL/expiry above so everything has expired

	if results, err := s.List(); err != nil {
		t.Errorf("List failed: %s", err)
	} else {
		if len(results) != 0 {
			t.Errorf("Expiry options were not effective, results :%v", spew.Sdump(results))
		}
	}

	// write the following records
	for i := 0; i < 10; i++ {
		s.Write(&Record{
			Key:   fmt.Sprintf("a%d", i),
			Value: []byte{},
		})
	}

	// read back a few records
	if results, err := s.Read("a", ReadLimit(5), ReadPrefix()); err != nil {
		t.Error(err)
	} else {
		if len(results) != 5 {
			t.Fatal("Expected 5 results, got ", len(results))
		}
		if !strings.HasPrefix(results[0].Key, "a") {
			t.Fatalf("Expected a prefix, got %s", results[0].Key)
		}
	}

	// read the rest back
	if results, err := s.Read("a", ReadLimit(30), ReadOffset(5), ReadPrefix()); err != nil {
		t.Fatal(err)
	} else {
		if len(results) != 5 {
			t.Fatal("Expected 5 results, got ", len(results))
		}
	}
}

func TestStorePaginationBoundsAndFilterOrder(t *testing.T) {
	stores := []struct {
		name string
		new  func(t *testing.T) Store
	}{
		{
			name: "file",
			new: func(t *testing.T) Store {
				return newTestFileStore(t)
			},
		},
		{
			name: "memory",
			new: func(t *testing.T) Store {
				return NewMemoryStore()
			},
		},
	}

	for _, tc := range stores {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.new(t)
			for i := 0; i < 10; i++ {
				if err := s.Write(&Record{Key: fmt.Sprintf("a%d", i), Value: []byte("v")}); err != nil {
					t.Fatal(err)
				}
			}
			for i := 0; i < 3; i++ {
				if err := s.Write(&Record{Key: fmt.Sprintf("b%d", i), Value: []byte("v")}); err != nil {
					t.Fatal(err)
				}
			}

			// Offset > limit must not panic and must return [offset : offset+limit].
			got, err := s.List(ListPrefix("a"), ListOffset(5), ListLimit(3))
			if err != nil {
				t.Fatalf("List(offset=5, limit=3): %v", err)
			}
			want := []string{"a5", "a6", "a7"}
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("List(offset=5, limit=3) = %v, want %v", got, want)
			}

			// Offset == limit must not return empty slice.
			got, err = s.List(ListPrefix("a"), ListOffset(5), ListLimit(5))
			if err != nil {
				t.Fatalf("List(offset=5, limit=5): %v", err)
			}
			want = []string{"a5", "a6", "a7", "a8", "a9"}
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("List(offset=5, limit=5) = %v, want %v", got, want)
			}

			// Offset without limit returns remaining keys from offset.
			got, err = s.List(ListPrefix("a"), ListOffset(7))
			if err != nil {
				t.Fatalf("List(offset=7): %v", err)
			}
			want = []string{"a7", "a8", "a9"}
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("List(offset=7) = %v, want %v", got, want)
			}

			// Offset past end returns empty slice without panicking.
			got, err = s.List(ListPrefix("a"), ListOffset(20), ListLimit(5))
			if err != nil {
				t.Fatalf("List(offset=20): %v", err)
			}
			if len(got) != 0 {
				t.Fatalf("List(offset=20) = %v, want empty", got)
			}

			// Prefix filter must run before limit/offset so later prefixes are reachable.
			got, err = s.List(ListPrefix("b"), ListLimit(2))
			if err != nil {
				t.Fatalf("List(prefix=b, limit=2): %v", err)
			}
			want = []string{"b0", "b1"}
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("List(prefix=b, limit=2) = %v, want %v", got, want)
			}

			// Same for Read with ReadPrefix + ReadOffset + ReadLimit.
			recs, err := s.Read("b", ReadPrefix(), ReadOffset(1), ReadLimit(2))
			if err != nil {
				t.Fatalf("Read(prefix=b, offset=1, limit=2): %v", err)
			}
			if len(recs) != 2 || recs[0].Key != "b1" || recs[1].Key != "b2" {
				t.Fatalf("Read(prefix=b, offset=1, limit=2) = %+v, want [b1 b2]", recs)
			}

			// Suffix filter must run before pagination on both List and Read.
			for i := 0; i < 3; i++ {
				if err := s.Write(&Record{Key: fmt.Sprintf("z%d_sfx", i), Value: []byte("v")}); err != nil {
					t.Fatal(err)
				}
			}
			got, err = s.List(ListSuffix("_sfx"), ListOffset(1), ListLimit(2))
			if err != nil {
				t.Fatalf("List(suffix=_sfx, offset=1, limit=2): %v", err)
			}
			want = []string{"z1_sfx", "z2_sfx"}
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("List(suffix=_sfx, offset=1, limit=2) = %v, want %v", got, want)
			}

			recs, err = s.Read("_sfx", ReadSuffix(), ReadOffset(1), ReadLimit(2))
			if err != nil {
				t.Fatalf("Read(suffix=_sfx, offset=1, limit=2): %v", err)
			}
			if len(recs) != 2 || recs[0].Key != "z1_sfx" || recs[1].Key != "z2_sfx" {
				t.Fatalf("Read(suffix=_sfx, offset=1, limit=2) = %+v, want [z1_sfx z2_sfx]", recs)
			}

			// Large uint limit/offset values must not overflow offset+limit or panic.
			got, err = s.List(ListPrefix("b"), ListOffset(1), ListLimit(math.MaxUint))
			if err != nil {
				t.Fatalf("List(offset=1, limit=MaxUint): %v", err)
			}
			want = []string{"b1", "b2"}
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("List(offset=1, limit=MaxUint) = %v, want %v", got, want)
			}

			recs, err = s.Read("_sfx", ReadSuffix(), ReadOffset(1), ReadLimit(math.MaxUint))
			if err != nil {
				t.Fatalf("Read(suffix=_sfx, offset=1, limit=MaxUint): %v", err)
			}
			if len(recs) != 2 || recs[0].Key != "z1_sfx" || recs[1].Key != "z2_sfx" {
				t.Fatalf("Read(suffix=_sfx, offset=1, limit=MaxUint) = %+v, want [z1_sfx z2_sfx]", recs)
			}

			got, err = s.List(ListPrefix("b"), ListOffset(math.MaxUint), ListLimit(1))
			if err != nil {
				t.Fatalf("List(offset=MaxUint, limit=1): %v", err)
			}
			if len(got) != 0 {
				t.Fatalf("List(offset=MaxUint, limit=1) = %v, want empty", got)
			}

			got, err = s.List(ListPrefix("b"), ListOffset(math.MaxUint), ListLimit(math.MaxUint))
			if err != nil {
				t.Fatalf("List(offset=MaxUint, limit=MaxUint): %v", err)
			}
			if len(got) != 0 {
				t.Fatalf("List(offset=MaxUint, limit=MaxUint) = %v, want empty", got)
			}
		})
	}
}
