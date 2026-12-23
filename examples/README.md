# Go Micro Examples

This directory contains runnable examples that take you through the Go Micro
lifecycle: start with a service, expose it as agent-usable capability, then
call services from agents.


## Quick Start

For a first service using the published v6.19.0 CLI and module, follow the
[Getting started guide](https://go-micro.dev/docs/quickstart.html). It needs no
model credentials. The repository examples below use the source checkout;
follow each example's README for its working directory and dependencies.
See the [examples wayfinding index](./INDEX.md) for a path by goal.

## Apps

[`app`](./app/) runs a task service, a session-aware agent and a browser UI in one executable, with a scripted no-key demo mode. The app package and this example are available in v6.19.0; check out that tag to run the released example.

## Recommended first-agent path

This path is the canonical services → agents route through the examples map. Debugging and observability wayfinding stays nearby once the first run works.

| Step | Start here | What you learn | Next step |
|------|------------|----------------|-----------|
| 1. First service | [Getting started](https://go-micro.dev/docs/quickstart.html) | Install the released CLI, create a basic RPC service and call it without a model. | Move to [`first-agent`](./first-agent/) to see a service used by an agent. |
| 2. First agent | [`first-agent`](./first-agent/) | Run the smallest service-backed agent with a deterministic mock model and no provider key. | Compare with [`agent-demo`](./agent-demo/) or the maintained 0-to-hero path in [`support`](./support/). |

| 3. Support agent | [`support`](./support/) | Call typed services through an agent with an approval gate. | Inspect the result and adapt the tools. |

For the shortest AI-tooling bridge, the MCP path is
[`mcp/hello`](./mcp/hello/) → [`mcp/crud`](./mcp/crud/) →
[`mcp/workflow`](./mcp/workflow/). For debugging and production hardening, keep
[`agent-wrap-tool`](./agent-wrap-tool/), [`agent-durable`](./agent-durable/), and
[`deployment`](./deployment/) nearby.

## Lifecycle map

### 1. Services — learn the runtime foundation

#### [hello-world](./hello-world/)
A small provider-free Go RPC service using the source checkout. From the
repository root, run `go run ./examples/hello-world`, then call it from a
second terminal with the micro CLI. For a released dependency, use the
published quickstart above.

#### [web-service](./web-service/)
HTTP web service with service discovery:
- HTTP handlers
- Service registration
- Health checks
- JSON REST API

**Run it:**
```bash
cd web-service
go run .
```

#### [multi-service](./multi-service/)
Multiple services in a single binary — the modular monolith pattern:
- Isolated server, client, store, and cache per service
- Shared registry and broker for inter-service communication
- Coordinated lifecycle with `service.Group`
- Start monolith, split later when you need to scale independently

**Run it:**
```bash
cd multi-service
go run .
```

#### [deployment](./deployment/)
Docker Compose deployment with MCP gateway, Consul registry, and Jaeger tracing:
- Production-like architecture in one `docker-compose up`
- Standalone MCP gateway connected to service registry
- Distributed tracing with OpenTelemetry + Jaeger

### 2. Agents — turn services into tool-using teammates

#### [first-agent](./first-agent/)
Smallest first agent: one notes service plus one scoped agent, backed by a deterministic mock model so `go run ./examples/first-agent` works without provider secrets.

#### [agent-demo](./agent-demo/)
A multi-service project management app with Projects,
Tasks, and Team services, seed data, and agent playground integration.

#### [agent-plan-delegate](./agent-plan-delegate/)
The two built-in agent capabilities in a small multi-agent system:
- **plan** — an agent records an ordered plan in its store-backed memory before doing multi-step work
- **delegate** — an agent hands a subtask to another agent (over RPC if it's registered, else to an ephemeral sub-agent)

#### [agent-wrap-tool](./agent-wrap-tool/)
Middleware around an agent's tool execution with `AgentWrapTool`, the tool-side analogue of client/server wrappers:
- **observe** — time every tool call and record per-tool metrics, correlated by call ID
- **retry** — re-run a call whose result is an error, recovering from a transient failure before the model sees it

#### [agent-durable](./agent-durable/)
Durable agent runs that can be checkpointed and resumed, useful once your first
agent needs predictable recovery behavior.

#### [agent-human-input](./agent-human-input/)
Human-in-the-loop agent interaction for decisions that need an explicit person
before the run can continue.

#### [agent-ollama](./agent-ollama/)
Local-model agent wiring for developers experimenting with Ollama-backed model
calls.

### 3. MCP and agent integration examples

See the [mcp/](./mcp/) directory for AI agent integration examples:
- **[hello](./mcp/hello/)** - Minimal MCP service (start here)
- **[crud](./mcp/crud/)** - CRUD contact book with full agent documentation
- **[workflow](./mcp/workflow/)** - Cross-service orchestration via AI agents
- **[documented](./mcp/documented/)** - All MCP features with auth scopes
- **[platform](./mcp/platform/)** - Platform-oriented MCP service example

## Other examples

### [auth](./auth/)
Authentication and authorization example.

### [graceful-stop](./graceful-stop/)
Graceful shutdown behavior for long-running services.

### [grpc](./grpc/)
go-micro v6 as a standard gRPC-compatible server: reflection enabled, callable
by grpcurl and any standard gRPC client.

### [grpc-interop](./grpc-interop/)
gRPC interoperability example.

## Coming Soon

- **pubsub-events** - Event-driven architecture with NATS

## Prerequisites

Some examples require external dependencies:

- **NATS**: `docker run -p 4222:4222 nats:latest`
- **Consul**: `docker run -p 8500:8500 consul:latest agent -dev -ui -client=0.0.0.0`
- **Redis**: `docker run -p 6379:6379 redis:latest`

## Contributing

To add a new example:

1. Create a new directory
2. Add a descriptive README.md
3. Include working code with comments
4. Add to this index under the lifecycle stage it supports
5. Ensure it runs with `go run .`
