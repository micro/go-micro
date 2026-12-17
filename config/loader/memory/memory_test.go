package memory

import (
	"errors"
	"strings"
	"testing"

	"go-micro.dev/v6/config/reader"
	"go-micro.dev/v6/config/source"
	memsource "go-micro.dev/v6/config/source/memory"
)

type failingValuesReader struct {
	reader.Reader
	err error
}

func (r *failingValuesReader) Values(*source.ChangeSet) (reader.Values, error) {
	return nil, r.err
}

func TestMemoryLoaderIncrementalLoadUpdatesValues(t *testing.T) {
	l := NewLoader(WithWatcherDisabled())
	defer l.Close()

	src1 := memsource.NewSource(memsource.WithJSON([]byte(`{"a":"1"}`)))
	if err := l.Load(src1); err != nil {
		t.Fatalf("first Load failed: %v", err)
	}
	if err := l.Sync(); err != nil {
		t.Fatalf("Sync failed: %v", err)
	}

	m := l.(*memory)
	v, err := m.vals.Get("a")
	if err != nil {
		t.Fatalf("Get(a) failed: %v", err)
	}
	if got := v.String(""); got != "1" {
		t.Fatalf("a = %q, want %q", got, "1")
	}

	src2 := memsource.NewSource(memsource.WithJSON([]byte(`{"b":"2"}`)))
	if err := l.Load(src2); err != nil {
		t.Fatalf("second Load failed: %v", err)
	}
	v, err = m.vals.Get("b")
	if err != nil {
		t.Fatalf("Get(b) failed: %v", err)
	}
	if got := v.String(""); got != "2" {
		t.Fatalf("b after incremental Load = %q, want %q", got, "2")
	}
}

func TestMemoryLoaderReloadReturnsValuesError(t *testing.T) {
	wantErr := errors.New("values parse failed")
	base := NewLoader(WithWatcherDisabled())
	defer base.Close()

	m := base.(*memory)
	m.opts.Reader = &failingValuesReader{Reader: m.opts.Reader, err: wantErr}

	src := memsource.NewSource(memsource.WithJSON([]byte(`{"a":"1"}`)))
	err := base.Load(src)
	if err == nil || !strings.Contains(err.Error(), wantErr.Error()) {
		t.Fatalf("Load err = %v, want substring %q", err, wantErr.Error())
	}
	if err := m.reload(); !errors.Is(err, wantErr) {
		t.Fatalf("reload err = %v, want %v", err, wantErr)
	}
}

func TestMemoryLoaderRejectsInvalidWatchedChange(t *testing.T) {
	l := NewLoader(WithWatcherDisabled())
	defer l.Close()
	m := l.(*memory)

	a := memsource.NewSource(memsource.WithJSON([]byte(`{"a":"1"}`)))
	b := memsource.NewSource(memsource.WithJSON([]byte(`{"b":"2"}`)))
	if err := l.Load(a, b); err != nil {
		t.Fatal(err)
	}

	previousSet, previousValues, previousSnapshot := m.sets[0], m.vals, m.snap
	assertUnchanged := func() {
		t.Helper()
		if m.sets[0] != previousSet || m.vals != previousValues || m.snap != previousSnapshot {
			t.Fatal("failed watched change modified the last valid configuration")
		}
	}

	if err := m.applySourceChange(0, &source.ChangeSet{Format: "json", Data: []byte("{")}); err == nil {
		t.Fatal("expected merge error")
	}
	assertUnchanged()

	originalReader := m.opts.Reader
	wantErr := errors.New("values parse failed")
	m.opts.Reader = &failingValuesReader{Reader: originalReader, err: wantErr}
	if err := m.applySourceChange(0, &source.ChangeSet{Format: "json", Data: []byte(`{"a":"3"}`)}); !errors.Is(err, wantErr) {
		t.Fatalf("applySourceChange err = %v, want %v", err, wantErr)
	}
	assertUnchanged()
	m.opts.Reader = originalReader

	// A valid event from another source must not inherit either rejected change.
	if err := m.applySourceChange(1, &source.ChangeSet{Format: "json", Data: []byte(`{"b":"4"}`)}); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"a": "1", "b": "4"} {
		v, err := m.Get(key)
		if err != nil {
			t.Fatal(err)
		}
		if got := v.String(""); got != want {
			t.Fatalf("%s = %q, want %q", key, got, want)
		}
	}
}
