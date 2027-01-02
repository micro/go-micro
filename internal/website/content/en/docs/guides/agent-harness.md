---
title: "The Agent Harness"
---

Go Micro's `agent` package combines a model, conversation memory, service tools,
and tool guardrails. `micro chat` uses this package for its development agent and
for routing requests between registered agents. A single registered agent is
called directly and owns its model and credentials.

The framework also supplies discovery, RPC and storage. Those support
agents, but are not substitutes for managing the model's conversation and tools.

## Build your own harness

These examples target the current source tree. Start with two offline checks
and an interrupted inventory reservation. Neither command needs an API key.

```sh
go run ./cmd/micro eval --json
go run ./examples/agent-durable
```

Use the existing agent options to control the work. For example, give a
weather assistant one service, at most four advertised tools and enough
budget for two full requests.

```go
a := agent.New(
    agent.Name("forecast"),
    agent.Services("weather"),
    agent.ToolScore(agent.Relevance), agent.MaxTools(4),
    agent.ContextWindow(8192, nil), agent.MaxTokens(512),
    agent.MaxInferenceTokens(16384), agent.MaxModelCalls(2),
    agent.ModelRetry(2, time.Second),
    agent.WithCheckpoint(agent.StoreCheckpoint(db, "forecast")),
)
```

Supply your own store as db and configure your model as usual. Ranking runs
after service filtering. It weights names above descriptions. A custom scorer
can hide tools with a negative score. Enforce permissions at dispatch too.
Ranking controls what the model sees.

The window reserves output and counts the serialized request, including
instructions, retrieved text, tools, history and results. The default estimate
uses one unit per JSON byte. Pass a provider tokenizer as the second argument
to ContextWindow for a closer count. Oldest turns drop from this request
only. If required content cannot fit, Ask returns ErrContextWindow.

MaxModelCalls and MaxInferenceTokens share a budget across Generate attempts,
plan continuations and local delegates. Each Ask or resume starts fresh.
Failed attempts consume their reservation. Set positive MaxTokens for a token
budget. Provider-internal loops, remote agents, billing and tool payments are
outside this estimate. Use the existing spend limit for paid tools.

For transient failures, add agent.Fallback with a model.NewFunc that configures
its own credentials and accepts the supplied tool handler and output limit.
Retries require ModelRetry. Only choose a fallback allowed to receive the same
data. After output or tool dispatch the retry cannot switch providers.
Direct Stream checks request size and does not switch providers.

### Inspect and recover

```sh
micro runs forecast
micro runs forecast RUN_ID
micro agent replay forecast RUN_ID
```

Use the same store and checkpoint namespace as the running agent. The timeline
shows model attempts and context estimates when recording is enabled. Replay
shows step names, status and attempts. Add --output before the agent name to
read a completed response, which can contain sensitive data. Replay never
calls the model or tools. To continue interrupted work use agent.Resume with
the original configuration and checkpoint. Reconcile uncertain tool outcomes
before retrying. Use a persistent store across process restarts.

### Measure your workload

Save this JSON as suite.json and run `micro eval --file suite.json --json`.

```json
[{"name":"delivery","prompt":"Use lookup once and report status","record":"delivered","contains":"delivered"}]
```

The offline fixture echoes the prompt, or calls lookup and echoes the record.
Each case checks a case-sensitive substring and checkpoint replay. Cases with
a record also require exactly one lookup. A failed case exits nonzero.
Compare models by repeating `--provider provider:model`. This sends the prompt
and potentially the record to each selected provider and may incur charges.
Compare pass rates, attempts, latency and reported usage on identical cases.
Zero usage may mean the provider omitted counts.

```sh
GOMAXPROCS=1 go test ./agent -run '^$' -bench '^BenchmarkHarnessContext$' -benchmem -count=3
```

On Linux amd64 (Xeon Platinum 8573C), three runs took 1.01–1.34 ms per
operation and allocated about 449 kB each. This ranks 1,000 tools, selects ten
and fits 500 messages into an 8,192-unit window reserving 512 for output.
One Go execution slot limits parallelism. This measures local preparation
and allocations only. It excludes inference, network latency and process RSS.

## Current limits

- Development chat saves conversations and plans. `/new` starts a separate
  conversation and `/resume ID` reopens one. Exiting still cancels local work;
  this is conversation persistence, not background execution.
- Generated services become available on the next message. Chat can generate
  services, but does not provide a general file-editing and shell coding agent.
- `micro chat --stream` shows tool events and chunks the completed answer;
  it does not stream provider tokens while the model generates.
- Checkpoints reuse recorded results. They do not make an external action and
  its checkpoint write atomic. An interruption between them can repeat an action;
  services must handle retries safely. See [durability](durability.md).

## The pieces, and what they map to

| Harness concern | In Go Micro | Status |
|---|---|---|
| Tools | Every service endpoint is an MCP-callable tool from registry metadata — no extra code | Shipped |
| Memory | Store-backed agent memory (`AgentMemory`), durable across restarts | Shipped |
| Guardrails | `MaxSteps`, `LoopLimit`, `ApproveTool`, tool wrappers — enforced at the call site | Shipped |
| Planning / delegation | Built-in `plan` and `delegate` tools on every agent | Shipped |
| Discovery & RPC | Registry + client; agents and services find and call each other | Shipped |
| Interop | MCP (tools), A2A (agents), x402 (paid tools) | Shipped |
| Resilience | Per-call timeout with context propagation; opt-in retry/backoff (`ModelRetry`) across the loop | Shipped |
| Durable runs | Checkpoint and resume an agent run with agent checkpoint storage | Shipped |
| Observability | `RunInfo` → OpenTelemetry spans for runs, model calls, tools, delegation, and failures; persisted run history | Shipped |
| Streaming | `model.Stream` through chat, agent, and A2A | In progress |

The "in progress" rows are exactly the roadmap's [Now and Next](/docs/roadmap.html),
and the work is happening in the open.

## Durable agent runs

Agents can persist their execution history to the `agent.Checkpoint` backend. A checkpointed `Ask` records the run id, original prompt, model result,
and completed tool calls. If the process restarts after a tool result has been saved but
before the model finishes, `AgentResume` continues the same run and returns the
recorded tool result instead of re-running the side effect. If a run already
completed, resume returns the persisted response without calling the model.

```go
agent := micro.NewAgent("conductor",
    micro.AgentProvider("anthropic"),
    micro.AgentWithCheckpoint(checkpoint),
)

resp, err := agent.Ask(ctx, "charge order 42 and send a receipt")
if err != nil {
    // On startup, or after a transient failure, discover unfinished work:
    pending, _ := micro.AgentPending(ctx, agent)
    for _, run := range pending {
        _, _ = micro.AgentResume(ctx, agent, run.ID)
    }
}
_ = resp
```

Use an agent when the model needs to choose tools and adapt its next action.
Keep deterministic business logic in services.

## Observing agent runs

Pass an OpenTelemetry tracer provider when you construct an agent to turn the
agent's `RunInfo` into spans:

```go
agent := micro.NewAgent("conductor",
    micro.AgentProvider("anthropic"),
    micro.AgentTraceProvider(otel.GetTracerProvider()),
)
```

A traced `Ask` emits a parent `agent.run` span plus child spans for
`agent.model.call` and `agent.tool.call`. Delegate tool calls are marked with
`agent.delegate=true`; ephemeral sub-agents start their own `agent.run` span with
`agent.run.parent_id` set to the delegating run, so a trace shows the hand-off
from service-like agent to sub-agent. Failure and refusal outcomes set error
status on the relevant span and are also recorded in the persisted run timeline.

Important span attributes include:

| Attribute | Meaning |
|---|---|
| `agent.run.id` | Stable run correlation ID surfaced as `model.RunInfo.RunID` |
| `agent.run.parent_id` | Parent run for delegated sub-agent work |
| `agent.name` | Agent that owns the run or call |
| `agent.model.provider` / `agent.model.name` | Provider and configured model for model calls |
| `agent.tool.name` | Tool invoked by the model |
| `agent.delegate` | Whether the tool call is a delegation boundary |
| `agent.latency_ms` | Elapsed time for the run/call |
| `agent.tokens.*` | Token usage when the provider reports it |

## Why services are the right substrate

An agent that does real work needs typed, discoverable, callable capabilities —
which is what a service is. The harness is credible *because* of the service
layer, not in spite of it:

- **Tools are services** — endpoint metadata becomes the tool schema; an RPC
  executes the call.
- **Agents are services** — they register, load-balance, expose `Agent.Chat`, and
  are reachable by other agents.
- **Safety lives at execution** — guardrails run on the one path every tool call
  takes.

## When to reach for it

Use Go Micro when the agent has to **operate a system**, not just answer a prompt
— when it needs real tools, state that survives, limits you can enforce, and a way
to be seen and called. If you only need a model in a loop, you don't need a
harness. When that loop has to touch production, you do.

## See also

- [Agents and Workflows](agents-and-workflows.md) — flows vs. agents
- [Agent Loops](agent-loops.md) — run-until-done, with a ceiling
- [Plan & Delegate](plan-delegate.md)
- [Agent Guardrails](agent-guardrails.md)
- [Provider Conformance](provider-conformance.md) — verified provider behavior
- [Roadmap](/docs/roadmap.html)
