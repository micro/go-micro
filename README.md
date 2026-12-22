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

## Features

- **Services:** RPC with streaming, message encoding and service discovery.
- **Agents:** models, conversation history, tools, background tasks, and recovery.
- **Apps:** services, agents and a web interface with a shared lifecycle.

## Getting started

Install the released CLI with Go 1.26 or newer:

```sh
go install go-micro.dev/v6/cmd/micro@v6.18.0
export PATH="$(go env GOPATH)/bin:$PATH"
```

### Work on an existing project

With a [model provider](https://go-micro.dev/docs/guides/chat-with-services.html) configured, run this from your project directory.

```sh
micro chat
```

Try asking “Where does this project start, and how do I run its tests?”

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

The current source checkout also supports `micro new assistant --type agent`
and `micro new myapp --type app`. The `--type` flag and browser app scaffold
are not in v6.18.0. See [getting started](https://go-micro.dev/docs/quickstart.html)
for separate source-development instructions and a plain Go service example.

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
