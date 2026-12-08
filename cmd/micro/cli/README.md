# Micro CLI

Create and run Go Micro services, agents and apps.

## Install

```sh
go install go-micro.dev/v6/cmd/micro@latest
```

The new `--type` options require the current source until the next release.
To try them from a Go Micro checkout:

```sh
go build -o micro ./cmd/micro
export MICRO_NEW_GO_MICRO_REPLACE="$PWD"
```

Use that binary to generate projects. The replacement points their dependencies
at the same checkout; it is only needed for source development.

## Create and run

```sh
micro new hello
micro new assistant --type agent
micro new myapp --type app
```

Service is the default. Each command creates a separate Go module and resolves
its dependencies. Run `micro run` inside the chosen directory. It builds, starts
and watches the project; Ctrl-C stops it. `go run .` also works.

## Interact

- Service: `micro call hello Hello.Call '{"name":"Alice"}'`.
- Agent: `micro chat assistant`. Configure the provider on the running agent.
- App: open the URL printed at startup, normally http://127.0.0.1:8080.

For one prompt, use `micro chat --prompt "Greet Alice" assistant`.
The app's service form works without a model; its chat explains how to configure one.

`--agent` remains an alias for `--type agent`. Service templates and protobuf
options remain available in `micro new --help`. Use `micro gateway` to expose
services over HTTP or MCP when needed.

[Documentation](https://go-micro.dev/docs/)
