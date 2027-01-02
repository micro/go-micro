package agent

import (
	"encoding/json"
	"errors"
	"github.com/urfave/cli/v2"
	goagent "go-micro.dev/v6/agent"
	"go-micro.dev/v6/store"
	"io"
	"strings"
)

func replay(c *cli.Context) error {
	if c.NArg() != 2 {
		return errors.New("usage: micro agent replay [--output] <agent> <run-id>")
	}
	run, ok, err := goagent.StoreCheckpoint(store.DefaultStore, c.Args().First()).Load(c.Context, c.Args().Get(1))
	if err != nil {
		return err
	}
	if !ok || run.ID != c.Args().Get(1) {
		return errors.New("agent checkpoint not found")
	}
	return writeCheckpoint(c.App.Writer, run, c.Bool("output"))
}

func writeCheckpoint(w io.Writer, run goagent.Run, show bool) error {
	// Step names contain serialized tool inputs. Never print them verbatim.
	type step struct {
		Name     string `json:"name"`
		Status   string `json:"status"`
		Attempts int    `json:"attempts"`
	}
	out := struct {
		ID       string            `json:"id"`
		Status   string            `json:"status"`
		Steps    []step            `json:"steps"`
		Response *goagent.Response `json:"response,omitempty"`
	}{ID: run.ID, Status: run.Status}
	for _, s := range run.Steps {
		name, rest, _ := strings.Cut(s.Name, ":")
		if name == "tool" {
			name, _, _ = strings.Cut(rest, ":")
		}
		out.Steps = append(out.Steps, step{name, s.Status, s.Attempts})
	}
	if run.Status == "done" {
		r, err := goagent.Replay(run)
		if err != nil {
			return err
		}
		if show {
			out.Response = r
		}
	} else if show {
		return errors.New("run not complete; use the original agent to resume")
	}
	return json.NewEncoder(w).Encode(out)
}
