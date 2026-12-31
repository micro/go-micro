package pgx

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"go-micro.dev/v6/store"
)

type errRow struct{ err error }

func (r errRow) Scan(...any) error { return r.err }

func TestRowToRecordErrors(t *testing.T) {
	s := &sqlStore{}

	if _, err := s.rowToRecord(errRow{pgx.ErrNoRows}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing row: got %v, want %v", err, store.ErrNotFound)
	}

	broken := errors.New("connection reset")
	if _, err := s.rowToRecord(errRow{broken}); !errors.Is(err, broken) {
		t.Fatalf("failed scan: got %v, want %v", err, broken)
	}
}
