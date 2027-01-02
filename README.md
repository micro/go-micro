# Go Micro

**Go Micro is an open-source agent harness and service framework for Go.**

Use `micro chat` to work on an existing project in your terminal, or embed
an agent in your own Go application. The harness manages model calls,
tool execution, conversation history and recovery.

Build services with RPC, discovery, messaging and storage. Agents can use
those services as tools, and the gateway can expose them over HTTP and MCP.
You can run services without an AI model.

[Mu](https://github.com/micro/mu) is a personal AI workspace built on Go Micro.
It uses the harness to give its assistant access to authorised services.

[Build your own harness](internal/website/content/en/docs/guides/agent-harness.md#build-your-own-harness)
or run the offline checks from current source with `go run ./cmd/micro eval`.

## Features

- **Services:** RPC with streaming, message encoding and service discovery.
- **Agents:** models, conversation history, tools, background tasks, and recovery.
- **Apps:** services, agents and a web interface with a shared lifecycle.

## Getting started

Install the released CLI with Go 1.26 or newer:

```sh
go install go-micro.dev/v6/cmd/micro@v6.19.0
export PATH="$(go env GOPATH)/bin:$PATH"
```

### Work on an existing project

With a [model provider](https://go-micro.dev/docs/guides/chat-with-services.html) configured, run this from your project directory.

```sh
micro chat
```

For a reproducible first task, use a disposable checkout of this repository:

```sh
git clone --branch v6.19.0 https://github.com/micro/go-micro.git
cd go-micro
micro chat
```

Ask the agent:

> Make an empty name return Hello stranger. Keep Hello Alice working, add
> an empty-name RPC assertion to TestGreeterRPC in examples/hello-world,
> and run go test -count=1 ./examples/hello-world.

Review each proposed write or command before approving it. After chat,
verify the result yourself:

```sh
git diff
go test -count=1 ./examples/hello-world
```

The diff should be confined to the greeting handler and its test. Model
responses vary; the test and the diff, not the agent's reply, establish success.
The [released CLI verification](https://github.com/micro/go-micro/actions/runs/51296808509)
executed this repository task using a scripted model, real approved edits,
and the RPC test. It also exercised session recovery. This is not evidence
of live-model coding quality.

### Build a service without a model

```sh
micro new hello
cd hello
micro run
```

In another terminal (with the CLI on your PATH), call the service:

```sh
micro call hello Hello.Call '{"name":"Alice"}'
```

No protobuf compiler is required. You can also scaffold a hosted agent with
`micro new assistant --agent`.

The released CLI also supports `micro new myapp --type app`.
See [getting started](https://go-micro.dev/docs/quickstart.html) for the
model-free service path and [apps](https://go-micro.dev/docs/apps.html)
for composing an application.

- [Build and run a service](https://go-micro.dev/docs/quickstart.html) — Go code and RPC; no model needed.
- [Expose services to agents](https://go-micro.dev/docs/guides/cli-gateway.html) — connect your existing agent through MCP, including reflected gRPC services.
- [Build a service with an agent](https://go-micro.dev/docs/agents.html) — scaffold, run, and chat with your service.
- [Chat with services](https://go-micro.dev/docs/guides/chat-with-services.html) — use Go Micro’s agent from the terminal.

Choose what you need. Chat does not require the gateway.

## Integrations

[Browse integrations](https://go-micro.dev/integrations.html), [propose one](https://github.com/micro/go-micro/issues/new?template=integration.md), or submit a listing PR. Community listings are free; sponsored placement and integration work help fund maintenance.

## Documentation

- [Index](https://go-micro.dev/docs/)
- [Protobuf](cmd/protoc-gen-micro/README.md)
- [PKG.go.dev](https://pkg.go.dev/go-micro.dev/v6)

## License

Apache 2.0
