package eval

import (
	"context"
	"errors"
	"testing"
)

func TestInvalidSuitesNeverStart(t *testing.T) {
	c := Case{Name: "a", Prompt: "b", Contains: "c"}
	for _, cases := range [][]Case{nil, {{}}, {c, c}} {
		if _, err := Run(context.Background(), cases); err == nil {
			t.Fatal("accepted invalid suite")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Run(ctx, []Case{c}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestOfflineDefault(t *testing.T) {
	rows, err := Run(context.Background(), []Case{{Name: "lookup", Prompt: "Read record", Record: "fresh", Contains: "fresh"}})
	if err != nil || len(rows) != 1 || !rows[0].Passed || rows[0].Provider != "eval-fixture" {
		t.Fatalf("%+v %v", rows, err)
	}
}
