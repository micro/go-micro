# Go Micro

Go Micro is a Go framework for building applications with services and agents.

It provides RPC, service discovery, messaging, storage, and configuration.
Agents use services as tools to carry out work.
The gateway exposes services through HTTP and MCP for other applications and agents.
Each component uses a Go interface with a default implementation that can be replaced.

## Features

- **Services:** RPC with streaming, message encoding and service discovery.
- **Agents:** models, conversation history, tools, background tasks, and recovery.
- **Apps:** services, agents and a web interface with a shared lifecycle.

## Getting started

Install the framework:

```sh
go get go-micro.dev/v6@latest
```

Create a project with the Micro CLI (the `--type` options require the current
source version until the next release):

```sh
micro new hello                     # service (default)
micro new assistant --type agent    # agent
micro new myapp --type app          # app
```

Run `micro run` inside the generated directory. Call a service with `micro call`,
talk to an agent with `micro chat`, or open an app in your browser.
Agent conversations require a configured model provider; service calls do not.
See [getting started](https://go-micro.dev/docs/quickstart.html) to install the CLI.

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
