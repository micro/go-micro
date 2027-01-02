// Package agent provides the Agent abstraction for Go Micro.
//
// An Agent is a service with an LLM inside it. It registers a Chat
// RPC endpoint, discovers its assigned services' tools, and
// orchestrates them intelligently.
//
//	agent := micro.NewAgent("task-mgr",
//	    micro.AgentServices("task"),
//	    micro.AgentPrompt("You manage tasks."),
//	    micro.AgentProvider("anthropic"),
//	)
//	agent.Run()
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	pb "go-micro.dev/v6/agent/proto"
	"go-micro.dev/v6/gateway/a2a"
	"go-micro.dev/v6/logger"
	"go-micro.dev/v6/model"
	"go-micro.dev/v6/server"
	"go-micro.dev/v6/store"

	_ "go-micro.dev/v6/model/anthropic"
	_ "go-micro.dev/v6/model/atlascloud"
	_ "go-micro.dev/v6/model/gemini"
	_ "go-micro.dev/v6/model/groq"
	_ "go-micro.dev/v6/model/litellm"
	_ "go-micro.dev/v6/model/minimax"
	_ "go-micro.dev/v6/model/mistral"
	_ "go-micro.dev/v6/model/ollama"
	_ "go-micro.dev/v6/model/openai"
	_ "go-micro.dev/v6/model/openrouter"
	_ "go-micro.dev/v6/model/together"
)

// Agent is the interface for an AI agent that manages services.
type Agent interface {
	Name() string
	Init(...Option)
	Options() Options
	Ask(ctx context.Context, message string) (*Response, error)
	Stream(ctx context.Context, message string) (model.Stream, error)
	Run() error
	Stop() error
	String() string
}

// Response is what an agent returns from Chat.
type Response struct {
	Reply     string
	ToolCalls []model.ToolCall
	Agent     string

	// RunID correlates this Ask with tool calls, trace spans, and the
	// persisted run timeline. ParentID is set when this response belongs
	// to a delegated sub-agent run.
	RunID    string
	ParentID string
}

type agentImpl struct {
	schedules scheduleState
	lifecycle sync.Mutex
	tasks     taskState
	onToken   func(string)
	toolErr   error
	opts      Options
	model     model.Model
	alternate model.Model
	tools     *model.Tools
	mem       Memory
	server    server.Server
	attached  bool
	mu        sync.Mutex
	sessionMu sync.Mutex
	sessions  map[string]*sessionLock

	// ephemeral marks a short-lived sub-agent created by delegation.
	// Ephemeral agents run with an isolated context: they load and
	// persist no history, and have no built-in tools (so they cannot
	// plan or re-delegate).
	ephemeral bool
	// Local delegates can dispatch only the exact endpoints they discovered.
	delegatedTools map[string]model.Tool

	// steps counts tool executions in the current Ask, for MaxSteps.
	steps int
	// spend counts reserved paid-tool spend in the current Ask, for MaxSpend.
	spend atomic.Int64
	// calls counts identical tool calls (name+args) in the current Ask,
	// for LoopLimit.
	calls map[string]int

	// runID correlates the tool calls of the current Ask; parentRunID is
	// the run that delegated to this one (set on ephemeral sub-agents).
	// Both are surfaced to tool wrappers via model.RunInfo on the context.
	runID       string
	parentRunID string

	// pause records a guardrail approval pause raised during the current
	// Ask. The model provider only sees a refused tool result; the agent
	// converts it into a durable paused run instead of completing the run.
	pause *approvalPause

	// currentRun points at the checkpoint record for the Ask currently
	// holding mu. Tool execution updates it so resumed runs can reuse
	// completed tool results without replaying side effects.
	currentRun *Run

	// delegateCalls collapses concurrent equivalent delegate tool calls so a
	// provider replay cannot fan out duplicate delegated side effects before the
	// durable delegate-result cache is written.
	delegateMu    sync.Mutex
	delegateCalls map[string]*delegateCall

	// stopCh lets Stop unblock Run. Without this, tests and harnesses that
	// start agents in goroutines can leave Run parked forever after the RPC
	// server has been stopped.
	stopCh chan struct{}
}

// New creates a new Agent.
func New(opts ...Option) Agent {
	return &agentImpl{
		opts: newOptions(opts...),
	}
}

// newEphemeral creates a short-lived sub-agent for a delegated subtask.
// It shares the parent's provider, model, and infrastructure but runs
// with an isolated context: it loads and persists no history and has no
// built-in tools (so it can neither plan nor re-delegate). Returns the
// concrete type because ephemeral is an internal construction detail,
// not a public option.
func newEphemeral(opts ...Option) *agentImpl {
	return &agentImpl{
		opts:      newOptions(opts...),
		ephemeral: true,
	}
}

func (a *agentImpl) Name() string {
	return a.opts.Name
}

func (a *agentImpl) Init(opts ...Option) {
	previousSession := a.opts.Session
	for _, o := range opts {
		o(&a.opts)
	}
	a.opts.resolveProvider()
	if previousSession != a.opts.Session {
		a.mem = nil
	}
	a.setup()
}

func (a *agentImpl) Options() Options {
	return a.opts
}

func (a *agentImpl) String() string {
	return "agent"
}

func (a *agentImpl) setup() {
	a.setupWithToolHandler(nil)
}

func (a *agentImpl) setupWithToolHandler(handler model.ToolHandler) {
	var modelOpts []model.Option
	modelOpts = append(modelOpts, model.WithAPIKey(a.opts.APIKey))
	if a.opts.Model != "" {
		modelOpts = append(modelOpts, model.WithModel(a.opts.Model))
	}
	if a.opts.BaseURL != "" {
		modelOpts = append(modelOpts, model.WithBaseURL(a.opts.BaseURL))
	}

	modelOpts = append(modelOpts, model.WithMaxTokens(a.opts.MaxTokens), model.WithEffort(a.opts.Effort))
	if a.opts.Temperature != nil {
		modelOpts = append(modelOpts, model.WithTemperature(*a.opts.Temperature))
	}

	// Reuse the existing tools instance: its name map is populated by
	// discoverTools, and rebuilding it here would orphan a base handler that
	// already captured the old instance (breaking StreamAsk tool resolution).
	if a.tools == nil {
		a.tools = model.NewTools(a.opts.Registry, model.ToolClient(a.opts.Client))
	}
	if handler == nil {
		handler = a.toolHandler()
	}
	next := handler
	handler = func(ctx context.Context, call model.ToolCall) model.ToolResult {
		if sent, ok := ctx.Value(attemptKey{}).(*atomic.Bool); ok {
			sent.Store(true)
		}
		return next(ctx, call)
	}
	a.alternate = nil
	if a.opts.fallback != nil {
		if alt := a.opts.fallback(model.WithToolHandler(handler), model.WithMaxTokens(a.opts.MaxTokens)); alt != nil {
			a.alternate = a.tracedModel(alt)
		}
	}
	modelOpts = append(modelOpts, model.WithToolHandler(handler))
	a.model = model.New(a.opts.Provider, modelOpts...)
	if a.model != nil {
		a.model = a.tracedModel(a.model)
	}

	if a.mem != nil {
		return
	}

	// Memory is pluggable. Use the configured one, otherwise the default
	// store-backed memory — except ephemeral sub-agents, which keep an
	// isolated, non-persistent context.
	switch {
	case a.opts.Memory != nil:
		a.mem = a.opts.Memory
	case a.ephemeral:
		a.mem = NewInMemory(a.opts.HistoryLimit)
	case a.opts.MemoryCompaction.MaxMessages > 0:
		a.mem = NewCompactingMemoryWithOptions(a.stateStore(), "history", a.opts.MemoryCompaction)
	case a.opts.MemoryRetrievalLimit > 0:
		a.mem = NewRetrievalMemory(a.stateStore(), "history", a.opts.MemoryRetrievalLimit)
	default:
		a.mem = NewMemory(a.stateStore(), "history", a.opts.HistoryLimit)
	}
}

// stateStore returns the agent's own state store, scoped to its name so
// memory and plan live in their own table ("agent/{name}") rather than a
// shared global one. The scoped handle injects the database/table per
// operation without mutating the underlying store.
func (a *agentImpl) stateStore() store.Store {
	return sessionStore(a.opts.Store, a.opts.Name, a.opts.Session)
}

// requestHistory returns the conversation history to send alongside the
// current message on the Ask path.
//
// A request carries history in Messages and the message being answered in
// Prompt, and providers build their payload as Messages followed by Prompt —
// see threadAnthropicMessages, which documents exactly that. askLocked records
// the current turn in memory before the request is built, so a Messages that
// already ends with the current message would send it to the model twice:
// once as history, once as the prompt.
//
// Trimming here rather than at each recording site keeps memory correct — the
// turn really did happen and must survive for the next request — while making
// the request carry it exactly once. The streaming path must NOT use this:
// it records the turn only after the stream starts, so its history cannot
// contain the current turn, and a trailing identical user message there is
// legitimate prior context (e.g. a retry after an interrupted stream).
func requestHistory(msgs []model.Message, message string) []model.Message {
	n := len(msgs)
	if n == 0 || message == "" {
		return msgs
	}
	last := msgs[n-1]
	if last.Role != "user" {
		return msgs
	}
	if s, ok := last.Content.(string); ok && s == message {
		return msgs[:n-1]
	}
	return msgs
}

// Ask sends a message and returns the agent's response.
// This is the programmatic API for direct use.
func (a *agentImpl) Ask(ctx context.Context, message string) (*Response, error) {
	return a.ask(ctx, message, a.parentRunID)
}

// Stream sends a message and returns a streaming model response. Tool-calling
// agent runs still use Ask; Stream is for chat turns where immediate token
// delivery is more important than tool orchestration.
func (a *agentImpl) Stream(ctx context.Context, message string) (model.Stream, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if a.model == nil {
		a.setup()
		if a.model == nil {
			return nil, fmt.Errorf("agent: unknown model provider %q", a.opts.Provider)
		}
	}
	toolList, err := a.discoverTools(message)
	if err != nil {
		return nil, fmt.Errorf("discover tools: %w", err)
	}
	runID := uuid.New().String()
	info, _ := model.RunInfoFrom(ctx)
	parentRunID := a.parentRunID
	if parentRunID == "" {
		parentRunID = info.RunID
	}
	info.RunID = runID
	info.ParentID = parentRunID
	info.Agent = a.opts.Name
	ctx = model.WithRunInfo(ctx, info)
	// Messages carries the history; Prompt carries the turn being answered.
	// Providers build their payload as Messages followed by Prompt, so
	// appending the current message here would send it to the model twice.
	// Memory has not recorded this turn yet (that happens after the stream
	// starts), so the copy is passed through untrimmed: a trailing user
	// message equal to this one is real prior context, not a duplicate.
	messages := append([]model.Message(nil), a.mem.Messages()...)
	req := &model.Request{
		Prompt:       message,
		SystemPrompt: a.buildPrompt(),
		Tools:        toolList,
		Messages:     messages,
	}
	n, err := a.fit(req)
	if err != nil {
		return nil, err
	}
	if a.opts.maxInference != 0 && (a.opts.MaxTokens <= 0 || n+a.opts.MaxTokens > a.opts.maxInference) {
		return nil, ErrModelBudget
	}
	stream, err := a.model.Stream(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		_ = stream.Close()
		return nil, err
	}
	a.mem.Add("user", message)
	return &memoryRecordingStream{stream: stream, memory: a.mem}, nil
}

// StreamChat serves the Agent.StreamChat RPC endpoint by forwarding stream-capable
// remote clients to the agent streaming path. If the model cannot stream, the
// underlying error is returned so callers can fall back to Agent.Chat.
func (a *agentImpl) StreamChat(ctx context.Context, stream pb.Agent_StreamChatStream) error {
	conversation, release, err := a.rpcSession(ctx)
	if err != nil {
		return err
	}
	defer release()
	a = conversation
	req, err := stream.Recv()
	if err != nil {
		return err
	}
	aiStream, err := a.streamAskAI(ctx, req.Message)
	if err != nil {
		return err
	}
	defer aiStream.Close()
	for {
		chunk, err := aiStream.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if chunk == nil || chunk.Reply == "" {
			continue
		}
		if err := stream.Send(&pb.ChatResponse{Reply: chunk.Reply, Agent: a.opts.Name}); err != nil {
			return err
		}
	}
}

// Pending returns checkpointed agent runs that have not completed.
func Pending(ctx context.Context, ag Agent) ([]Run, error) {
	a, ok := ag.(*agentImpl)
	if !ok {
		return nil, fmt.Errorf("agent pending: unsupported agent implementation %T", ag)
	}
	return a.pending(ctx)
}

// ResumePending resumes every checkpointed agent run that has not completed
// yet, in the same oldest-first order returned by Pending.
//
// It is a convenience for service startup and recovery loops: after recreating
// an agent with the same checkpoint store, call ResumePending to drain the
// durable backlog without listing and resuming each run manually. If any run
// fails again, ResumePending stops and returns that run id with the error so
// callers can log, alert, or retry later without hiding the failing run.
func ResumePending(ctx context.Context, ag Agent) (string, error) {
	a, ok := ag.(PendingResumer)
	if !ok {
		return "", fmt.Errorf("agent resume pending: unsupported agent implementation %T", ag)
	}
	return a.ResumePending(ctx)
}

// PendingResumer is the optional capability for recovering checkpointed backlog.
type PendingResumer interface {
	ResumePending(context.Context) (string, error)
}

func (a *agentImpl) ResumePending(ctx context.Context) (string, error) {
	runs, err := a.pending(ctx)
	if err != nil {
		return "", err
	}
	for _, run := range runs {
		if _, err := a.resume(ctx, run.ID); err != nil {
			return run.ID, err
		}
	}
	return "", nil
}

func (a *agentImpl) ask(ctx context.Context, message, parentRunID string) (*Response, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.model == nil {
		a.setup()
	}

	return a.askLocked(ctx, uuid.New().String(), message, parentRunID, nil, true)
}

func (a *agentImpl) askLocked(ctx context.Context, runID, message, parentRunID string, existing *Run, addUserMessage bool) (*Response, error) {
	if a.model == nil {
		return nil, fmt.Errorf("agent: unknown model provider %q", a.opts.Provider)
	}
	// An interrupted tool may already have changed external state. Leave
	// the record untouched until its owner reconciles the outcome.
	if existing != nil {
		for _, step := range existing.Steps {
			if strings.HasPrefix(step.Name, "tool:") && step.Status == "in_progress" {
				return nil, fmt.Errorf("agent run %s: unknown outcome for interrupted tool; reconcile before resuming", runID)
			}
		}
	}
	toolList, err := a.discoverTools(message)
	if err != nil {
		return nil, fmt.Errorf("discover tools: %w", err)
	}

	if addUserMessage {
		a.mem.Add("user", message)
	}
	active := activeHistory{}
	if memory, ok := a.mem.(*storeMemory); ok && a.opts.Memory == nil && !a.ephemeral {
		active = activeHistory{name: a.opts.Name, session: a.opts.Session, prompt: message, archived: memory.retrieveAll}
	}
	ctx = context.WithValue(ctx, activeHistoryKey{}, active)
	ctx = a.withBudget(ctx)
	a.steps = 0
	a.spend.Store(0)
	a.calls = map[string]int{}
	a.pause = nil
	a.toolErr = nil

	// Correlate this run's tool calls and surface lineage to wrappers. Keep
	// the flow origin recovered from RPC metadata while assigning this agent
	// execution its own child run identity.
	a.runID = runID
	info, _ := model.RunInfoFrom(ctx)
	if existing != nil {
		if info.Flow == "" {
			info.Flow = existing.OriginFlow
		}
		if info.Step == "" {
			info.Step = existing.OriginStep
		}
		if info.Dispatch == "" {
			info.Dispatch = existing.Dispatch
		}
		if info.Trigger == "" {
			info.Trigger = existing.Trigger
		}
	}
	if parentRunID == "" {
		parentRunID = info.RunID
	}
	info.RunID = a.runID
	info.ParentID = parentRunID
	info.Agent = a.opts.Name
	ctx = model.WithRunInfo(ctx, info)
	run := a.newCheckpointRun(runID, message, parentRunID, info, existing)
	a.currentRun = &run
	defer func() { a.currentRun = nil }()
	if err := a.saveRun(ctx, run); err != nil {
		return nil, err
	}
	ctx, endRun := a.startRun(ctx, message)
	if existing != nil {
		a.recordTimelineEvent(ctx, RunEvent{Time: time.Now(), RunID: runID, ParentID: parentRunID, Agent: a.opts.Name, Kind: "resume", Name: run.State.Stage})
	}
	defer func() { endRun(err) }()

	approvalMessages, err := a.resolveApprovedCalls(ctx, &run, toolList)
	if err != nil {
		return nil, err
	}
	messages := append(a.mem.Messages(), approvalMessages...)
	if recall, ok := a.mem.(MemoryRecall); ok && a.opts.MemoryRecallLimit > 0 {
		if recalled := recall.Recall(message, a.opts.MemoryRecallLimit); len(recalled) > 0 {
			messages = append([]model.Message{{
				Role:    "system",
				Content: "Relevant recalled memory follows; use it as durable prior context without assuming the whole conversation was replayed.",
			}}, append(recalled, messages...)...)
		}
	}

	// Some providers satisfy a saved plan one outstanding item per turn,
	// especially when the final item delegates to another agent. Allow enough
	// continuations for the services → agents → workflows harness to complete
	// every planned side effect without weakening the final unfinished-plan guard.
	const maxPlanCompletionTurns = 6
	var resp *model.Response
	for planCompletionTurn := 0; ; planCompletionTurn++ {
		resp, err = a.generate(ctx, &model.Request{
			Prompt:       message,
			SystemPrompt: a.buildPrompt(),
			Tools:        toolList,
			Messages:     requestHistory(messages, message),
		}, model.GeneratePolicy{
			Timeout:     a.opts.ModelTimeout,
			MaxAttempts: a.opts.ModelMaxAttempts,
			Backoff:     a.opts.ModelRetryBackoff,
			Jitter:      a.opts.ModelRetryJitter,
		}, model.WithTokenHandler(a.onToken))
		if a.toolErr != nil {
			err = a.toolErr
		}
		if a.pause != nil && a.pause.ApprovalID != "" && a.toolErr == nil {
			return nil, pendingApproval(run)
		}
		if err != nil {
			run.Status = agentRunFailureStatus(err)
			failureKind := model.ClassifyError(err)
			attempts := agentRunFailureAttempts(err)
			err = agentOperationalError(err)
			if a.currentRun != nil {
				run.Steps = a.currentRun.Steps
			}
			if len(run.Steps) == 0 {
				run.Steps = []StepRecord{{Name: agentAskStep}}
			}
			run.Steps[0].Status = run.Status
			run.Steps[0].Attempts = attempts
			run.Steps[0].Error = err.Error()
			run.Steps[0].ErrorKind = string(failureKind)
			_ = a.saveRun(ctx, run)
			return nil, err
		}
		if a.pause != nil && a.opts.Checkpoint != nil {
			run.Status = "paused"
			run.State.Stage = agentApprovalStep
			run.State.Data = []byte(message)
			if a.pause.Tool == toolHumanInput {
				run.State.Stage = agentInputStep
				_ = run.State.Set(inputPause{OriginalMessage: message, Prompt: a.pause.Message})
			}
			run.Steps[0].Status = "paused"
			run.Steps[0].Error = a.pause.Message
			run.Steps[0].Result = a.pause.Tool
			if err := a.saveRun(ctx, run); err != nil {
				return nil, err
			}
			kind := PauseApproval
			if a.pause.Tool == toolHumanInput {
				kind = PauseInput
			}
			return nil, &PausedError{RunID: run.ID, Kind: kind, Tool: a.pause.Tool, Reason: a.pause.Message}
		}

		if len(resp.ToolCalls) == 0 {
			if calls, answer, ok := a.executeTextToolCalls(ctx, resp.Reply, toolList); ok {
				resp.ToolCalls = calls
				if resp.Answer == "" {
					resp.Answer = answer
				}
				trimmedReply := strings.TrimSpace(resp.Reply)
				if strings.HasPrefix(trimmedReply, "{") || strings.HasPrefix(trimmedReply, "[") || strings.HasPrefix(trimmedReply, "```") {
					resp.Reply = ""
				}
			}
		} else if calls, answer, ok := a.executeAdditionalTextToolCalls(ctx, resp.Reply, toolList, resp.ToolCalls); ok {
			resp.ToolCalls = append(resp.ToolCalls, calls...)
			if answer != "" {
				if resp.Answer == "" {
					resp.Answer = answer
				} else {
					resp.Answer += "\n" + answer
				}
			}
		}

		if a.toolErr != nil {
			return nil, a.toolErr
		}
		if a.pause != nil && a.pause.ApprovalID != "" {
			return nil, pendingApproval(run)
		}

		if a.opts.Checkpoint != nil {
			if unfinished := a.unfinishedPlanSteps(); len(unfinished) > 0 && planCompletionTurn < maxPlanCompletionTurns {
				if resp.Reply != "" {
					a.mem.Add("assistant", resp.Reply)
				}
				if resp.Answer != "" {
					a.mem.Add("assistant", resp.Answer)
				}
				message = fmt.Sprintf("Continue the same run by calling the required tool(s) for the unfinished plan steps below. Do not repeat completed work, do not provide a final answer yet, and complete at least one unfinished step this turn if a matching tool is available. Unfinished plan steps: %s", strings.Join(unfinished, ", "))
				a.mem.Add("user", message)
				messages = a.mem.Messages()
				continue
			}
		}
		if toolName := partialTextToolCallName(resp.Reply, toolList); len(resp.ToolCalls) == 0 && toolName != "" && planCompletionTurn < maxPlanCompletionTurns {
			if resp.Reply != "" {
				a.mem.Add("assistant", resp.Reply)
			}
			message = fmt.Sprintf("Your previous response started a %q tool call but did not finish valid tool-call markup or JSON arguments, so no tool was executed. Retry the same step now by emitting one complete valid tool call for %q. Do not describe the action in prose, and do not claim completion until the tool call succeeds.", toolName, toolName)
			a.mem.Add("user", message)
			messages = a.mem.Messages()
			continue
		}
		break
	}

	if resp.Reply != "" {
		a.mem.Add("assistant", resp.Reply)
	}
	if resp.Answer != "" {
		a.mem.Add("assistant", resp.Answer)
	}

	reply := resp.Reply
	if resp.Answer != "" {
		if reply != "" {
			reply += "\n\n"
		}
		reply += resp.Answer
	}

	completedToolCalls := checkpointToolCalls(run.Steps)
	if a.currentRun != nil {
		completedToolCalls = checkpointToolCalls(a.currentRun.Steps)
	}
	res := &Response{
		Reply:     reply,
		ToolCalls: mergeCheckpointToolCalls(completedToolCalls, resp.ToolCalls),
		Agent:     a.opts.Name,
		RunID:     a.runID,
		ParentID:  parentRunID,
	}
	if a.opts.Checkpoint != nil {
		if unfinished := a.unfinishedPlanSteps(); len(unfinished) > 0 {
			err = fmt.Errorf("agent run %s has unfinished plan steps: %s", run.ID, strings.Join(unfinished, ", "))
			run.Status = "failed"
			run.State.Stage = agentAskStep
			run.State.Data = []byte(message)
			if a.currentRun != nil {
				run.Steps = a.currentRun.Steps
			}
			if len(run.Steps) == 0 {
				run.Steps = []StepRecord{{Name: agentAskStep}}
			}
			run.Steps[0].Status = "failed"
			run.Steps[0].Error = err.Error()
			_ = a.saveRun(ctx, run)
			return nil, err
		}
	}
	run.Status = "done"
	run.State.Stage = ""
	if b, marshalErr := json.Marshal(res); marshalErr == nil {
		run.State.Data = b
	}
	if a.currentRun != nil {
		run.Steps = a.currentRun.Steps
	}
	if len(run.Steps) == 0 {
		run.Steps = []StepRecord{{Name: agentAskStep}}
	}
	run.Steps[0].Status = "done"
	run.Steps[0].Attempts++
	run.Steps[0].Result = reply
	if err := a.saveRun(ctx, run); err != nil {
		return nil, err
	}
	return res, nil
}

// Chat implements the proto AgentHandler interface for RPC.
// @example {"message": "What tasks are overdue?"}
func (a *agentImpl) Chat(ctx context.Context, req *pb.ChatRequest, rsp *pb.ChatResponse) error {
	conversation, release, err := a.rpcSession(ctx)
	if err != nil {
		return err
	}
	defer release()
	a = conversation
	resp, err := a.ask(ctx, req.Message, req.ParentId)
	if err != nil {
		return err
	}
	rsp.Reply = resp.Reply
	rsp.Agent = resp.Agent
	rsp.RunId = resp.RunID
	rsp.ParentId = resp.ParentID
	for _, tc := range resp.ToolCalls {
		input, _ := json.Marshal(tc.Input)
		rsp.ToolCalls = append(rsp.ToolCalls, &pb.ToolCall{
			Id:     tc.ID,
			Name:   tc.Name,
			Input:  string(input),
			Result: tc.Result,
		})
	}
	return nil
}

// Run starts the agent as a service with a Chat RPC endpoint.
func (a *agentImpl) startServer() (<-chan struct{}, error) {
	a.lifecycle.Lock()
	defer a.lifecycle.Unlock()
	if a.attached {
		return nil, errors.New("agent: attached to a service; run the service instead")
	}
	a.tasks.mu.Lock()
	stopped := a.tasks.stopped
	a.tasks.mu.Unlock()
	if stopped {
		return nil, errors.New("agent: host has stopped")
	}

	if a.model == nil {
		a.setup()
		if a.model == nil {
			return nil, fmt.Errorf("agent: unknown model provider %q", a.opts.Provider)
		}
	}

	serverOpts := []server.Option{
		server.Name(a.opts.Name),
		server.Address(a.opts.Address),
		server.Registry(a.opts.Registry),
	}
	if a.opts.Broker != nil {
		serverOpts = append(serverOpts, server.Broker(a.opts.Broker))
	}
	a.server = server.NewServer(serverOpts...)

	if err := a.registerHandlers(a.server); err != nil {
		return nil, err
	}
	if err := a.server.Start(); err != nil {
		return nil, fmt.Errorf("failed to start agent: %w", err)
	}

	return a.startHost(), nil
}

func (a *agentImpl) Run() error {
	stopCh, err := a.startServer()
	if err != nil {
		return err
	}

	fmt.Printf("Agent %s registered (manages: %s)\n", a.opts.Name, strings.Join(a.opts.Services, ", "))

	// Optionally serve the agent directly over the A2A protocol, calling
	// Ask in-process — no separate gateway needed to be queried by URL.
	if a.opts.A2AAddress != "" {
		card := a2a.Card(a.opts.Name, "http://localhost"+a.opts.A2AAddress, "", a.opts.Services)
		handler := a2a.NewAgentStreamHandler(card, func(ctx context.Context, text string) (string, error) {
			resp, err := a.Ask(ctx, text)
			if err != nil {
				return "", err
			}
			return resp.Reply, nil
		}, a.streamAskAI)
		go func() {
			if err := http.ListenAndServe(a.opts.A2AAddress, handler); err != nil {
				fmt.Printf("agent %s A2A server: %v\n", a.opts.Name, err)
			}
		}()
		fmt.Printf("Agent %s serving A2A on %s\n", a.opts.Name, a.opts.A2AAddress)
	}

	select {
	case <-stopCh:
		return nil
	case <-a.schedules.done:
		err := a.schedules.err
		_ = a.Stop()
		if errors.Is(err, context.Canceled) {
			return nil
		}
		return fmt.Errorf("agent schedules: %w", err)
	}
}

func (a *agentImpl) Stop() error {
	a.lifecycle.Lock()
	a.tasks.mu.Lock()
	a.tasks.stopped = true
	a.tasks.mu.Unlock()
	if a.schedules.cancel != nil {
		a.schedules.cancel()
	}
	done := a.schedules.done
	a.lifecycle.Unlock()
	if done != nil {
		<-done
	}
	a.stopTasks()
	a.lifecycle.Lock()
	defer a.lifecycle.Unlock()
	if a.stopCh != nil {
		close(a.stopCh)
		a.stopCh = nil
	}
	if a.server != nil && !a.attached {
		return a.server.Stop()
	}
	return nil
}

func (a *agentImpl) discoverTools(prompt ...string) ([]model.Tool, error) {
	all, err := a.tools.Discover()
	if err != nil {
		return nil, err
	}

	var scoped []model.Tool
	for _, t := range all {
		if agentEndpoint(t.OriginalName) {
			continue
		}
		if a.opts.Services == nil {
			scoped = append(scoped, t)
			continue
		}
		for _, svc := range a.opts.Services {
			if strings.HasPrefix(t.OriginalName, svc+".") {
				scoped = append(scoped, t)
				break
			}
		}
	}

	// Developer-registered custom tools (WithTool).
	for i := range a.opts.tools {
		scoped = append(scoped, a.opts.tools[i].def)
	}

	// Expose the agent's own capabilities (plan, delegate) as tools.
	// Ephemeral sub-agents don't get them.
	if !a.ephemeral {
		scoped = append(scoped, builtinTools()...)
	}
	limit := a.opts.MaxTools
	if a.opts.score != nil || limit > 0 && len(scoped) > limit {
		sort.SliceStable(scoped, func(i, j int) bool {
			if scoped[i].Name == scoped[j].Name {
				return scoped[i].OriginalName < scoped[j].OriginalName
			}
			return scoped[i].Name < scoped[j].Name
		})
		scoped = a.rank(strings.Join(prompt, " "), scoped)
	}
	if limit > 0 && len(scoped) > limit {
		dropped := make([]string, 0, len(scoped)-limit)
		for _, tool := range scoped[limit:] {
			dropped = append(dropped, tool.Name)
		}
		logger.Warnf("agent %s: MaxTools=%d omitted tools: %s", a.opts.Name, limit, strings.Join(dropped, ", "))
		scoped = scoped[:limit]
	}
	if a.ephemeral {
		a.delegatedTools = make(map[string]model.Tool, len(scoped)*2)
		for _, tool := range scoped {
			a.delegatedTools[tool.Name] = tool
			a.delegatedTools[tool.OriginalName] = tool
		}
	}
	return scoped, nil
}

func (a *agentImpl) buildPrompt() string {
	var base string
	switch {
	case a.opts.Prompt != "":
		base = a.opts.Prompt
	case len(a.opts.Services) > 0:
		base = fmt.Sprintf("You are the %s agent. You manage these services: %s. Use the available tools to fulfill requests.",
			a.opts.Name, strings.Join(a.opts.Services, ", "))
	default:
		base = fmt.Sprintf("You are the %s agent. Use the available tools to fulfill requests.", a.opts.Name)
	}

	// Keep the agent oriented: surface its saved plan, if any.
	if !a.ephemeral {
		if plan := a.loadPlan(); plan != "" {
			base += "\n\nYour current plan (update it with the plan tool as you make progress):\n" + plan
		}
	}
	return base
}
