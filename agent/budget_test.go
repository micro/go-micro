package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"go-micro.dev/v6/model"
	"go-micro.dev/v6/registry"
)

func TestContextWindow(t *testing.T) {
	a := newTestAgent(MaxTokens(4), ContextWindow(9, func(r *model.Request) (int, error) { return 2 + len(r.Messages), nil }))
	history := []model.Message{{Role: "system", Content: "pinned"}, {Role: "user", Content: "old"}, {Role: "tool", Content: "result"}, {Role: "assistant", Content: "old answer"}, {Role: "user", Content: "recent"}, {Role: "assistant", Content: "new answer"}}
	req := &model.Request{Messages: history, Prompt: "keep"}
	n, err := a.fit(req)
	if err != nil || n != 5 || len(req.Messages) != 3 || req.Messages[0].Content != "pinned" || req.Messages[1].Content != "recent" || history[1].Content != "old" || req.Prompt != "keep" {
		t.Fatalf("fit: %+v %d %v", req, n, err)
	}
	a = newTestAgent(ContextWindow(100, nil), MaxTokens(20))
	for _, req := range []*model.Request{{Prompt: strings.Repeat("a", 100)}, {Tools: []model.Tool{{Name: "read", Description: strings.Repeat("x", 100)}}}, {Messages: []model.Message{{Role: "tool", Content: strings.Repeat("x", 110)}}}} {
		if _, err := a.fit(req); !errors.Is(err, ErrContextWindow) {
			t.Fatalf("expected overflow %v", err)
		}
	}
	if _, err := a.Stream(context.Background(), "hello"); !errors.Is(err, ErrContextWindow) {
		t.Fatal(err)
	}
	if _, err := a.Ask(context.Background(), "hello"); !errors.Is(err, ErrContextWindow) {
		t.Fatal(err)
	}
}

func TestScopedToolScore(t *testing.T) {
	reg := registry.NewMemoryRegistry()
	for _, name := range []string{"secret", "weather"} {
		if err := reg.Register(&registry.Service{Name: name, Version: "1", Nodes: []*registry.Node{{Id: name}}, Endpoints: []*registry.Endpoint{{Name: "Service.Lookup"}}}); err != nil {
			t.Fatal(err)
		}
	}
	a := newTestAgent(WithRegistry(reg), Services("weather"), MaxTools(1), ToolScore(func(s string, tool model.Tool) int {
		if strings.HasPrefix(tool.OriginalName, "secret.") {
			t.Error("scorer saw excluded service")
		}
		return Relevance(s, tool)
	}))
	tools, err := a.discoverTools("use lookup once and report the delivery status")
	if err != nil || len(tools) != 1 || tools[0].OriginalName != "weather.Service.Lookup" {
		t.Fatalf("%v %v", tools, err)
	}
}

func TestAttemptPolicy(t *testing.T) {
	for _, tc := range []struct {
		name                      string
		code, calls, tokens, want int
		dispatch                  bool
	}{
		{"switch", 503, 2, 40, 2, false}, {"no-auth-retry", 401, 2, 40, 1, false}, {"calls", 503, 1, 40, 1, false}, {"tokens", 503, 2, 39, 1, false}, {"side-effect", 503, 2, 40, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() { fakeGen = nil }()
			attempts := 0
			fakeGen = func(ctx context.Context, opts model.Options, req *model.Request) (*model.Response, error) {
				attempts++
				if opts.Model == "backup" {
					return &model.Response{Reply: "recovered"}, nil
				}
				if tc.dispatch {
					opts.ToolHandler(ctx, model.ToolCall{Name: "read", ID: "one"})
				}
				return nil, &model.HTTPError{Code: tc.code}
			}
			a := newTestAgent(APIKey("primary-only"), Model("first"), MaxTokens(10), ContextWindow(100, func(*model.Request) (int, error) { return 10, nil }), MaxModelCalls(tc.calls), MaxInferenceTokens(tc.tokens), ModelRetry(2, time.Millisecond),
				WithTool("read", "read", nil, func(context.Context, map[string]any) (string, error) { return "done", nil }),
				Fallback(func(opts ...model.Option) model.Model {
					o := model.NewOptions(opts...)
					if o.APIKey != "" || o.BaseURL != "" || o.ToolHandler == nil || o.MaxTokens != 10 {
						t.Error("incorrect provider isolation")
					}
					return model.New("fake", append(opts, model.WithModel("backup"))...)
				}))
			r, err := a.Ask(context.Background(), "hello")
			if attempts != tc.want {
				t.Fatalf("attempts %d, want %d, error %v", attempts, tc.want, err)
			}
			if tc.want == 2 {
				if err != nil || r.Reply != "recovered" {
					t.Fatal(err, r)
				}
			} else if err == nil {
				t.Fatal("unexpected success")
			}
			if (tc.name == "calls" || tc.name == "tokens") && !errors.Is(err, ErrModelBudget) {
				t.Fatal(err)
			}
		})
	}
}

func TestReplayStrict(t *testing.T) {
	for _, r := range []Run{{Status: "pending"}, {ID: "wrong", Status: "done", State: State{Data: []byte(`{"RunID":"another"}`)}}} {
		if _, err := Replay(r); err == nil {
			t.Fatal("invalid replay")
		}
	}
}

func BenchmarkHarnessContext(b *testing.B) {
	a := newTestAgent(ContextWindow(8192, nil), MaxTokens(512), ToolScore(Relevance))
	var messages []model.Message
	for range 250 {
		messages = append(messages, model.Message{Role: "user", Content: "check the forecast"}, model.Message{Role: "assistant", Content: strings.Repeat("x", 100)})
	}
	tools := make([]model.Tool, 1000)
	for i := range tools {
		tools[i] = model.Tool{Name: fmt.Sprintf("service_%d", i), Description: "find weather"}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		req := model.Request{Prompt: "weather", Messages: messages, Tools: a.rank("weather", tools)[:10]}
		if _, err := a.fit(&req); err != nil {
			b.Fatal(err)
		}
	}
}
