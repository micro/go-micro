package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/urfave/cli/v2"
	goagent "go-micro.dev/v6/agent"
	"go-micro.dev/v6/agent/eval"
	"go-micro.dev/v6/cmd"
	"go-micro.dev/v6/model"
)

func init() {
	cmd.Register(&cli.Command{Name: "eval", Usage: "Check agent replies, scoped lookup and checkpoint replay offline or with explicit providers",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "file", Usage: "JSON array of name, prompt, optional record and contains"},
			&cli.StringSliceFlag{Name: "provider", Usage: "Opt in to a provider[:model] (repeat to compare, may incur charges)"},
			&cli.BoolFlag{Name: "json", Usage: "Print machine-readable results"},
		}, Action: evaluate})
}

func evaluate(c *cli.Context) error {
	cases := []eval.Case{
		{Name: "prompt", Prompt: "Reply with exactly READY", Contains: "READY"},
		{Name: "service", Prompt: "Use lookup once and report the delivery status.", Record: "delivered", Contains: "delivered"},
	}
	if c.NArg() != 0 {
		return errors.New("usage: micro eval [--file suite.json] [--provider provider:model] [--json]")
	}
	if path := c.String("file"); path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		cases = nil
		if err = json.Unmarshal(b, &cases); err != nil {
			return err
		}
	}
	providers := c.StringSlice("provider")
	if len(providers) == 0 {
		providers = []string{"eval-fixture"}
	}
	var rows []eval.Result
	for _, id := range providers {
		name, m, _ := strings.Cut(id, ":")
		if name == "" || strings.TrimSpace(name) != name {
			return errors.New("eval: invalid provider")
		}
		key := ""
		if name != "eval-fixture" {
			key = os.Getenv(model.APIKeyEnv(name))
		}
		results, err := eval.Run(c.Context, cases, goagent.Provider(name), goagent.Model(m), goagent.BaseURL(""), goagent.APIKey(key), goagent.MaxTokens(512), goagent.MaxSteps(3), goagent.MaxModelCalls(2))
		if err != nil {
			return err
		}
		rows = append(rows, results...)
	}
	return report(c.App.Writer, rows, c.Bool("json"))
}

func report(w io.Writer, rows []eval.Result, asJSON bool) error {
	failed := 0
	for _, r := range rows {
		status := "PASS"
		if !r.Passed {
			status = "FAIL"
			failed++
		}
		if !asJSON {
			fmt.Fprintf(w, "%s %s %s %s %dms attempts=%d lookups=%d input=%d output=%d %s\n", status, r.Provider, r.Model, r.Name, r.DurationMS, r.Attempts, r.Calls, r.Usage.InputTokens, r.Usage.OutputTokens, r.Failure)
		}
	}
	if asJSON {
		if err := json.NewEncoder(w).Encode(rows); err != nil {
			return err
		}
	}
	if failed != 0 {
		return fmt.Errorf("eval: %d of %d checks failed", failed, len(rows))
	}
	return nil
}
