// Package eval checks isolated agent turns against repeatable fixtures.
package eval

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go-micro.dev/v6/agent"
	"go-micro.dev/v6/model"
	"go-micro.dev/v6/registry"
	"go-micro.dev/v6/store"
)

// Case checks a reply and, when Record is present, requires a real call to
// the local lookup fixture. Only Prompt and the tool output reach the model.
type Case struct {
	Name     string `json:"name"`
	Prompt   string `json:"prompt"`
	Record   string `json:"record,omitempty"`
	Contains string `json:"contains"`
}

// Result omits prompts, credentials, provider errors and response contents.
type Result struct {
	Name       string      `json:"name"`
	Provider   string      `json:"provider"`
	Model      string      `json:"model,omitempty"`
	Passed     bool        `json:"passed"`
	Failure    string      `json:"failure,omitempty"`
	DurationMS int64       `json:"duration_ms"`
	Attempts   int         `json:"attempts"`
	Calls      int64       `json:"lookup_calls"`
	Usage      model.Usage `json:"usage"`
}

// Run uses a fresh store, empty registry and scoped tools for each case.
// The default fixture echoes the prompt or lookup result. Supply trusted
// agent options to opt in to a live provider.
func Run(ctx context.Context, cases []Case, opts ...agent.Option) ([]Result, error) {
	if len(cases) == 0 {
		return nil, errors.New("eval: empty suite")
	}
	seen := map[string]bool{}
	for _, c := range cases {
		if strings.TrimSpace(c.Name) == "" || seen[c.Name] || strings.TrimSpace(c.Prompt) == "" || strings.TrimSpace(c.Contains) == "" {
			return nil, errors.New("eval: require unique names, prompts and nonempty expectations")
		}
		seen[c.Name] = true
	}
	results := make([]Result, 0, len(cases))
	for _, c := range cases {
		if err := ctx.Err(); err != nil {
			return results, err
		}
		results = append(results, check(ctx, c, opts))
	}
	return results, ctx.Err()
}

func check(ctx context.Context, c Case, opts []agent.Option) Result {
	db := store.NewMemoryStore()
	cp := agent.StoreCheckpoint(db, "eval")
	var calls atomic.Int64
	var mu sync.Mutex
	var events []agent.RunEvent
	options := append([]agent.Option{agent.Provider("eval-fixture"), agent.Model(""), agent.BaseURL(""), agent.APIKey("")}, opts...)
	options = append(options, agent.Name("eval"), agent.ToolScore(func(_ string, t model.Tool) int {
		if t.Name == "lookup" && c.Record != "" {
			return 1
		}
		return -1
	}),
		agent.Services(), agent.WithRegistry(registry.NewMemoryRegistry()),
		agent.WithStore(db), agent.WithMemory(agent.NewInMemory(10)), agent.WithCheckpoint(cp),
		agent.OnRunEvent(func(e agent.RunEvent) {
			if e.Kind == "model" {
				mu.Lock()
				events = append(events, e)
				mu.Unlock()
			}
		}),
		agent.WrapTool(func(next model.ToolHandler) model.ToolHandler {
			return func(ctx context.Context, call model.ToolCall) model.ToolResult {
				if c.Record == "" || call.Name != "lookup" {
					return model.ToolResult{ID: call.ID, Refused: model.RefusedApproval, Content: "fixture only"}
				}
				return next(ctx, call)
			}
		}))
	if c.Record != "" {
		options = append(options, agent.WithTool("lookup", "Read the current record", map[string]any{}, func(context.Context, map[string]any) (string, error) {
			calls.Add(1)
			return c.Record, nil
		}))
	}
	a := agent.New(options...)
	start := time.Now()
	reply, err := a.Ask(ctx, c.Prompt)
	r := Result{Name: c.Name, DurationMS: time.Since(start).Milliseconds(), Calls: calls.Load(), Provider: a.Options().Provider, Model: a.Options().Model}
	mu.Lock()
	defer mu.Unlock()
	for _, e := range events {
		r.Attempts++
		r.Provider = e.Provider
		r.Model = e.Model
		r.Usage.InputTokens += e.Tokens.InputTokens
		r.Usage.OutputTokens += e.Tokens.OutputTokens
		r.Usage.TotalTokens += e.Tokens.TotalTokens
	}
	switch {
	case err != nil:
		r.Failure = string(model.ClassifyError(err))
	case c.Record != "" && r.Calls != 1:
		r.Failure = "expected one lookup"
	case !strings.Contains(reply.Reply, c.Contains):
		r.Failure = "reply mismatch"
	default:
		run, ok, loadErr := cp.Load(ctx, reply.RunID)
		if loadErr != nil || !ok {
			r.Failure = "checkpoint missing"
			break
		}
		recorded, replayErr := agent.Replay(run)
		if replayErr != nil || recorded.Reply != reply.Reply || calls.Load() != r.Calls {
			r.Failure = "replay mismatch"
			break
		}
		r.Passed = true
	}
	return r
}
