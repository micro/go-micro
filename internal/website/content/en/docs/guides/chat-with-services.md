---
title: "Chat with services"
params:
  exclude_search: false
---

Use Go Micro’s agent to call your services from a terminal conversation.
You do not need the gateway or an external MCP client.

## Before you start

Install the released CLI v6.19.0 with Go 1.26 or newer:

```sh
go install go-micro.dev/v6/cmd/micro@v6.19.0
export PATH="$(go env GOPATH)/bin:$PATH"
```

Keep the `notes` service running from the **Write a service** section of the
[service quickstart](../quickstart.md). Check discovery before starting chat:

```sh
micro call notes Notes.List '{}'
```

The CLI and service must use the same registry. See
[service discovery](../services.md#discovery) if multicast is unavailable.

## Start chat

```sh
micro chat
```

This starts the built-in development agent, even when other agents are registered. On first use,
choose a provider, enter its key, and select a model. Requests use that provider
account. Ask **“What notes do I have?”** and check the service call in the tool
activity. The quickstart service returns “Review the release” and
“Update the documentation”.

To connect to a registered agent, use `micro chat NAME` or `/agent NAME` in chat;
the running agent owns its model configuration. You do not need to start a
second agent or enter its credentials in the client.

To host chat on your own service, use `micro new weather --agent` with the
released v6.19.0 CLI, or attach an agent using `service.Handle`.
See [New → Run → Chat](../agents.md#new--run--chat) for the scaffold and Go API.

Use `/agents` to list available agents and `/agent micro` to return to the built-in
agent. The prompt shows the active agent, and conversations stay separate.
These routing controls are available in v6.18.0 and later.

**Verification:** the [17 December 2026 published-release diagnostic](https://github.com/micro/go-micro/actions/runs/50001772426/job/154129549674)
exercised local CLI chat, explicit remote agent connections and contextual
follow-up using real service RPC, NATS discovery and a scripted model. Live
model-provider behavior was not tested. The [v6.19.0 terminal fixture](https://github.com/micro/go-micro/actions/runs/51296353142)
verified the released CLI's local workspace chat, approvals and session recovery;
this service-backed chat walkthrough has not been repeated on v6.19.0.
