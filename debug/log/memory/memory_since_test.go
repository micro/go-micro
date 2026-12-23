package memory

import (
	"testing"
	"time"

	"go-micro.dev/v6/debug/log"
)

func messages(records []log.Record) []interface{} {
	out := make([]interface{}, 0, len(records))
	for _, r := range records {
		out = append(out, r.Message)
	}
	return out
}

func TestReadSinceAndCount(t *testing.T) {
	lg := NewLog(log.Size(10))
	for _, m := range []string{"a", "b", "c"} {
		_ = lg.Write(log.Record{Message: m})
	}
	time.Sleep(10 * time.Millisecond)
	mark := time.Now()
	time.Sleep(10 * time.Millisecond)

	// nothing was logged after mark: Count must not bring back older logs
	got, err := lg.Read(log.Since(mark), log.Count(2))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("Since(mark) + Count(2) with no newer logs: expected no records, got %v", messages(got))
	}
	got, _ = lg.Read(log.Since(mark))
	if len(got) != 0 {
		t.Fatalf("Since(mark) with no newer logs: expected no records, got %v", messages(got))
	}

	for _, m := range []string{"d", "e", "f"} {
		_ = lg.Write(log.Record{Message: m})
	}

	// Count limits the logs since mark to the first ones after it
	got, _ = lg.Read(log.Since(mark), log.Count(2))
	if want := []interface{}{"d", "e"}; !equal(messages(got), want) {
		t.Fatalf("Since(mark) + Count(2): expected %v, got %v", want, messages(got))
	}
	got, _ = lg.Read(log.Since(mark), log.Count(5))
	if want := []interface{}{"d", "e", "f"}; !equal(messages(got), want) {
		t.Fatalf("Since(mark) + Count(5): expected %v, got %v", want, messages(got))
	}

	// without Since, Count returns the last logs
	got, _ = lg.Read(log.Count(2))
	if want := []interface{}{"e", "f"}; !equal(messages(got), want) {
		t.Fatalf("Count(2): expected %v, got %v", want, messages(got))
	}
}

func equal(a, b []interface{}) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
