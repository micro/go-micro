package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	goagent "go-micro.dev/v6/agent"
	"go-micro.dev/v6/agent/eval"
)

func TestEvaluationReport(t *testing.T) {
	cases := []eval.Case{{Name: "service", Prompt: "private question", Record: "secret result", Contains: "result"}, {Name: "mismatch", Prompt: "private question", Contains: "absent"}}
	rows, err := eval.Run(context.Background(), cases, goagent.Provider("eval-fixture"))
	if err != nil || len(rows) != 2 || !rows[0].Passed || rows[0].Calls != 1 || rows[1].Passed || rows[1].Calls != 0 {
		t.Fatal(rows, err)
	}
	for _, jsonMode := range []bool{true, false} {
		var b bytes.Buffer
		if report(&b, rows, jsonMode) == nil || strings.Contains(b.String(), "private") || strings.Contains(b.String(), "secret") || jsonMode && !json.Valid(b.Bytes()) {
			t.Fatal(b.String())
		}
	}
}

func TestCheckpointOutput(t *testing.T) {
	run := goagent.Run{ID: "one", Status: "done", State: goagent.State{Data: []byte(`{"RunID":"one","Reply":"secret answer"}`)}, Steps: []goagent.StepRecord{{Name: `tool:lookup:{"key":"secret"}`, Result: "secret", Error: "secret", Status: "done"}}}
	var b bytes.Buffer
	if err := writeCheckpoint(&b, run, false); err != nil || strings.Contains(b.String(), "secret") || !strings.Contains(b.String(), "lookup") {
		t.Fatal(b.String(), err)
	}
	b.Reset()
	if err := writeCheckpoint(&b, run, true); err != nil || !strings.Contains(b.String(), "secret answer") {
		t.Fatal(err)
	}
	run.Status = "waiting"
	if writeCheckpoint(&b, run, true) == nil {
		t.Fatal("incomplete run replayed")
	}
}
