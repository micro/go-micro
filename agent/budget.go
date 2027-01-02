package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"go-micro.dev/v6/model"
)

// ContextWindow limits the estimated request plus MaxTokens reserved for output.
// The default counts JSON bytes conservatively. A custom counter can account
// for provider framing and tokenization. Zero disables the limit.
func ContextWindow(tokens int, count func(*model.Request) (int, error)) Option {
	return func(o *Options) { o.window = tokens; o.count = count }
}

// ToolScore orders already scoped tools before MaxTools. Higher scores win.
// A negative score hides a tool from this request.
// Ranking affects visibility only. Use service grants and wrappers for access.
func ToolScore(score func(string, model.Tool) int) Option {
	return func(o *Options) { o.score = score }
}

// Relevance scores distinct prompt terms found in the tool name or description.
func Relevance(prompt string, t model.Tool) int {
	words := func(s string) []string {
		return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	}
	terms := map[string]bool{}
	for _, w := range words(prompt) {
		terms[w] = true
	}
	n := 0
	for _, w := range words(t.Name + " " + t.OriginalName) {
		if terms[w] {
			n += len(terms) + 1
			delete(terms, w)
		}
	}
	for _, w := range words(t.Description) {
		if terms[w] {
			n++
			delete(terms, w)
		}
	}
	return n
}

func (a *agentImpl) rank(prompt string, tools []model.Tool) []model.Tool {
	if a.opts.score == nil {
		return tools
	}
	type ranked struct {
		tool  model.Tool
		score int
	}
	order := make([]ranked, len(tools))
	for i, t := range tools {
		order[i] = ranked{t, a.opts.score(prompt, t)}
	}
	sort.SliceStable(order, func(i, j int) bool { return order[i].score > order[j].score })
	for i, r := range order {
		if r.score < 0 {
			return tools[:i]
		}
		tools[i] = r.tool
	}
	return tools
}

// ErrContextWindow means the required request cannot fit without losing
// instructions, the current prompt, or an unfinished exchange.
var ErrContextWindow = errors.New("agent: context window exceeded")

func (a *agentImpl) fit(req *model.Request) (int, error) {
	if a.opts.window == 0 && a.opts.maxInference == 0 {
		return 0, nil
	}
	window := a.opts.window
	if window == 0 {
		window = math.MaxInt
	}
	if a.opts.MaxTokens < 0 || window <= a.opts.MaxTokens {
		return 0, ErrContextWindow
	}
	limit := window - a.opts.MaxTokens
	count := a.opts.count
	if count == nil {
		count = func(r *model.Request) (int, error) { b, err := json.Marshal(r); return len(b), err }
	}
	// Keep system instructions and the newest suffix of complete turns.
	// Never modify the original history or leave a tool reply without its turn.
	original := req.Messages
	starts := []int{0}
	for i, m := range original {
		if i > 0 && m.Role == "user" {
			starts = append(starts, i)
		}
	}
	if len(original) > 0 && original[len(original)-1].Role == "assistant" {
		starts = append(starts, len(original))
	}
	selectHistory := func(cut int) {
		if cut == 0 {
			req.Messages = original
			return
		}
		msgs := make([]model.Message, 0, len(original))
		for _, m := range original[:cut] {
			if m.Role == "system" {
				msgs = append(msgs, m)
			}
		}
		req.Messages = append(msgs, original[cut:]...)
	}
	// Find the smallest prefix to drop. Try the full history first.
	lo, hi := 0, len(starts)
	best, size := -1, 0
	for lo < hi {
		mid := lo + (hi-lo)/2
		if lo == 0 {
			mid = 0
		}
		selectHistory(starts[mid])
		n, err := count(req)
		if err != nil {
			return 0, fmt.Errorf("agent: count context: %w", err)
		}
		if n < 0 {
			return 0, errors.New("agent: negative context size")
		}
		if n <= limit {
			best, size = mid, n
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	if best < 0 {
		req.Messages = original
		return 0, ErrContextWindow
	}
	selectHistory(starts[best])
	return size, nil
}

// MaxModelCalls limits Generate attempts in one Ask, including retries,
// continuations and local delegation. Provider-internal HTTP calls are opaque.
func MaxModelCalls(n int) Option { return func(o *Options) { o.maxCalls = n } }

// Fallback supplies a separately configured provider on transient retries.
// It receives the agent's tool handler and output limit, never primary credentials.
// Enable retries with ModelRetry. Stream does not switch providers.
func Fallback(newModel model.NewFunc) Option { return func(o *Options) { o.fallback = newModel } }

// ErrModelBudget is returned before an attempt would exceed MaxModelCalls.
var ErrModelBudget = errors.New("agent: model call budget exhausted")

// MaxInferenceTokens bounds estimated input plus reserved MaxTokens per
// Generate attempt across one Ask, including failed attempts and local delegates.
// Configure a positive MaxTokens. This is not provider billing or a spend limit.
func MaxInferenceTokens(n int) Option { return func(o *Options) { o.maxInference = n } }

type budgetKey struct{}
type inferenceBudget struct {
	mu            sync.Mutex
	calls, tokens int
}

func (b *inferenceBudget) reserve(n int) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.calls <= 0 || b.tokens < n {
		return false
	}
	b.calls--
	b.tokens -= n
	return true
}

func (a *agentImpl) withBudget(ctx context.Context) context.Context {
	if ctx.Value(budgetKey{}) != nil || a.opts.maxCalls == 0 && a.opts.maxInference == 0 {
		return ctx
	}
	b := &inferenceBudget{calls: a.opts.maxCalls, tokens: a.opts.maxInference}
	if b.calls == 0 {
		b.calls = math.MaxInt
	}
	if b.tokens == 0 {
		b.tokens = math.MaxInt
	}
	return context.WithValue(ctx, budgetKey{}, b)
}

type attemptKey struct{}
type attemptModel struct {
	model.Model
	alternate  model.Model
	cost       int
	dispatched atomic.Bool
}

func (m *attemptModel) Generate(ctx context.Context, req *model.Request, opts ...model.GenerateOption) (*model.Response, error) {
	if m.dispatched.Load() {
		return nil, errors.New("agent: refusing retry after tool dispatch")
	}
	if b, ok := ctx.Value(budgetKey{}).(*inferenceBudget); ok && !b.reserve(m.cost) {
		return nil, ErrModelBudget
	}
	selected := m.Model
	if info, ok := model.RunInfoFrom(ctx); ok && info.Attempt > 1 && m.alternate != nil {
		selected = m.alternate
	}
	return selected.Generate(context.WithValue(ctx, attemptKey{}, &m.dispatched), req, opts...)
}

func (a *agentImpl) generate(ctx context.Context, req *model.Request, policy model.GeneratePolicy, opts ...model.GenerateOption) (*model.Response, error) {
	before := len(req.Messages)
	n, err := a.fit(req)
	if err != nil {
		return nil, err
	}
	if a.opts.window > 0 || a.opts.maxInference > 0 {
		info, _ := model.RunInfoFrom(ctx)
		a.recordTimelineEvent(ctx, RunEvent{Time: time.Now(), ParentID: info.ParentID, RunID: info.RunID, Agent: a.opts.Name, Kind: "context",
			Name: fmt.Sprintf("estimated=%d reserved=%d dropped=%d tools=%d", n, a.opts.MaxTokens, before-len(req.Messages), len(req.Tools)),
		})
	}
	m := a.model
	if a.alternate != nil || ctx.Value(budgetKey{}) != nil {
		cost := 0
		if a.opts.maxInference != 0 {
			if a.opts.MaxTokens <= 0 {
				return nil, fmt.Errorf("%w: set positive MaxTokens", ErrModelBudget)
			}
			cost = n + a.opts.MaxTokens
		}
		m = &attemptModel{Model: m, alternate: a.alternate, cost: cost}
	}
	return model.GenerateWithRetry(ctx, m, req, policy, opts...)
}
