---
title: "Getting started"
params:
  docs_main: true
  exclude_search: false
---

Build and run a Go service, then call it over RPC. No model or agent is needed.

## Install the released CLI

With [Go 1.26 or newer](https://go.dev/doc/install):

```sh
go install go-micro.dev/v6/cmd/micro@v6.18.0
export PATH="$(go env GOPATH)/bin:$PATH"
micro --version
```

On Linux or macOS, you can alternatively install the published CLI archive
for that version (Go is still needed to build projects):

```sh
curl -fsSL https://go-micro.dev/install.sh | MICRO_VERSION=v6.18.0 sh
```

Follow the installer's PATH instructions if needed. The following examples
target v6.18.0. Ensure `MICRO_NEW_GO_MICRO_REPLACE` is unset when using the
released CLI; local replacements are for source development only.

## Generate and run a service

From a directory where you want to create a project:

```sh
micro new hello
cd hello
micro run
```

Leave it running. In another terminal, with the same CLI on your PATH:

```sh
micro call hello Hello.Call '{"name":"Alice"}'
```

The generated handler returns a greeting containing `Hello Alice`. No model
credentials or protobuf compiler are required. Stop the service with Ctrl-C
when finished.

Discovery uses multicast DNS by default. If the call reports that `hello`
is not found even though the service is running, check local network access.
On macOS 15 and later, local network privacy can block multicast for some
processes. Use an ordinary terminal and check System Settings → Privacy &
Security → Local Network if an app needs permission. See [Apple's local
network privacy guidance](https://developer.apple.com/documentation/technotes/tn3179-understanding-local-network-privacy).
GitHub-hosted macOS runners also have a [known multicast restriction](https://github.com/actions/runner-images/issues/10924).
If multicast is unavailable, use a shared registry such as NATS for both the
service and the CLI; see [Services](services.md#discovery). Running as root
or disabling system security is not required for normal Go Micro use.

To talk to a running service, start `micro chat` in another terminal and
configure a model provider. Alternatively, scaffold a hosted agent with
`micro new assistant --agent` from the parent directory, then enter
`assistant`, configure the provider (for example, set `OPENAI_API_KEY` in the
service terminal), and run `micro run`. Connect from another terminal with
`micro chat assistant`.

## Write a service

Alternatively, create a separate project from the parent directory:

```sh
mkdir my-app
cd my-app
go mod init example.com/my-app
go get go-micro.dev/v6@v6.18.0
```

Save this as `main.go`. Replace the handler body with your application's logic:

```go
package main

import (
    "context"
    "log"

    micro "go-micro.dev/v6"
)

type ListRequest struct{}
type ListResponse struct {
    Notes []string `json:"notes"`
}

type Notes struct{}

func (n *Notes) List(ctx context.Context, req *ListRequest, rsp *ListResponse) error {
    rsp.Notes = []string{"Review the release", "Update the documentation"}
    return nil
}

func main() {
    service := micro.NewService("notes")
    service.Init()
    if err := service.Handle(new(Notes)); err != nil {
        log.Fatal(err)
    }
    if err := service.Run(); err != nil {
        log.Fatal(err)
    }
}
```

Start it and leave it running:

```sh
go mod tidy
go run .
```

In a second terminal:

```sh
micro call notes Notes.List '{}'
```

The response contains `Review the release` and `Update the documentation`.
The service is named `notes`; the operation is `Notes.List`.

Your service is running and can be called by other applications. You can stop here.

## Choose what to do next

- [Test the service through MCP with Python](guides/mcp-python-client.md). No model required.
- [Expose it to Claude Code through MCP](guides/services-with-claude-code.md).
- [Talk to it with micro chat](guides/chat-with-services.md). No gateway required.

## Build further

- [Services](services.md): service calls, discovery, and protobuf contracts.
- [Agents](agents.md): define your own agent in Go.

## Preview project types from current source (not released)

The `--type` flag and app scaffold are not available in v6.18.0. To try them,
build a separate CLI from the current Go Micro checkout. From its root:

```sh
export MICRO_NEW_GO_MICRO_REPLACE="$(pwd)"
go build -o /tmp/micro-source ./cmd/micro
```

Change to a directory outside the checkout before generating projects. Use the
source binary explicitly so it does not replace your released CLI:

```sh
/tmp/micro-source new assistant --type agent
/tmp/micro-source new myapp --type app
```

Use distinct project names if those directories already exist. Run
`/tmp/micro-source run` inside either generated directory. For the agent,
configure a model provider in the service terminal and use
`/tmp/micro-source chat assistant` in another terminal. For the app, open
http://127.0.0.1:8080; its service form does not need a model, but agent
interactions do. Stop one project before running the other.

The replacement environment variable makes generated projects use the checkout;
these are source-development projects, not verification of a released module.
Unset `MICRO_NEW_GO_MICRO_REPLACE` before returning to released scaffolding.
