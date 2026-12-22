package run_test

import (
	"context"
	"errors"
	"testing"

	"go-micro.dev/v6/agent/run"
	"go-micro.dev/v6/store"
)

type checkpointReadFault struct {
	store.Store
	err error
}

func (s checkpointReadFault) List(...store.ListOption) ([]string, error) {
	return []string{"saved"}, nil
}

func (s checkpointReadFault) Read(string, ...store.ReadOption) ([]*store.Record, error) {
	return nil, s.err
}

func TestCheckpointLoadAndListReadFailure(t *testing.T) {
	ctx := context.Background()
	failure := errors.New("backend unavailable")
	for _, tc := range []struct {
		name    string
		readErr error
		wantErr error
	}{
		{"backend", failure, failure},
		{"deleted", store.ErrNotFound, nil},
		{"empty", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cp := run.StoreCheckpoint(checkpointReadFault{err: tc.readErr}, "assistant")
			_, found, err := cp.Load(ctx, "saved")
			if found || !errors.Is(err, tc.wantErr) {
				t.Errorf("Load: found=%v, err=%v, want false, %v", found, err, tc.wantErr)
			}
			runs, err := cp.List(ctx)
			if len(runs) != 0 || !errors.Is(err, tc.wantErr) {
				t.Errorf("List: runs=%v, err=%v, want empty, %v", runs, err, tc.wantErr)
			}
		})
	}
}
