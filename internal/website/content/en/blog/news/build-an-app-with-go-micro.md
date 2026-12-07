---
title: "Build an app with Go Micro"
linkTitle: "Build an app with Go Micro"
date: 2026-12-07
description: "A task service, an agent and a web interface, running together in one application."
category:
- tutorial
tags:
- apps
- agents
- services
---

Go Micro started with service communication. A service defines operations that
other services can call. Agents use those same operations as tools. An app gives
people an interface to both.

The new `app` package brings services, agents and a web interface into one
process. The [tasks example](https://github.com/micro/go-micro/tree/master/examples/app)
shows what that means: add a task with a button, or ask an agent to add it. Both
paths call the same service.

## Run the app

The example is on `master`. Use a source checkout with Go 1.26 or later rather
than assuming it is in your installed release:

```sh
git clone https://github.com/micro/go-micro.git
cd go-micro
go run ./examples/app --demo
```

Open [127.0.0.1:8080](http://127.0.0.1:8080). Sign in with `alice` and
`alice-demo`. Add a task called “Review the proposal”, then ask the agent:

- `list tasks`
- `add task Test the app`
- `complete task 1`

Changes appear in the task list. The chat shows tool activity as the agent works.
You can stop an unfinished request; changes already made remain.

**Demo mode is scripted, not an AI model.** It runs the real service, agent,
tool discovery and streaming path without making external model requests.
For a live model, configure the provider and account passwords as described in
the [example README](https://github.com/micro/go-micro/blob/master/examples/app/README.md),
then run without `--demo`.

## Services own the work

The task service defines three operations: `Tasks.List`, `Tasks.Create` and
`Tasks.Complete`. It owns the task data and checks which tasks the caller can
access.

The browser calls those operations through explicit HTTP routes. For example,
this route from the app exposes task creation:

```go
mux.Handle("POST /api/tasks",
    web.Call[CreateRequest, Task](svc.Client(), "tasks", "Tasks.Create"))
```

`web.Call` decodes the JSON request and calls the service through its Go Micro
client. The application chooses which operations to expose.

## Agents use the same service

An agent selects the services it can use with `agent.Services("tasks")`.
Go Micro discovers their operations and derives the tool schemas. You do not
write a second task implementation for the model.

The example gives its organizer instructions to check existing tasks before
acting and an approval callback that allows only the three task operations.
The service still checks ownership on every call. An agent's instructions do
not replace authorization.

The chat route uses an agent client:

```go
mux.Handle("POST /api/chat",
    web.Chat(agent.NewClient("organizer", svc.Client())))
```

`web.Chat` returns a complete response to JSON clients, or streams text and tool
events when the browser requests `text/event-stream`. It uses the existing
agent execution path.

## Put them together

Once the service, agent and HTTP routes are defined, `app` manages their shared
infrastructure and lifecycle. The composition in the example is:

```go
application := app.New(
    app.Name("tasks"),
    app.Address(c.Address),
    app.Services(svc),
    app.Agents(organizer),
    app.WrapHandler(authorizeRPC(access)),
)

application.Init(app.Web(authenticate(c.Passwords, access, mux)))
```

These are excerpts from the [complete application](https://github.com/micro/go-micro/blob/master/examples/app/app.go).
The authentication functions are example code, not framework requirements.
The entry point calls `application.Run()`.

The app starts the services, hosts the agent and serves the UI. It shares a
registry and broker within the process, and shuts the components down together.
`web` handles HTTP; the UI can be plain HTML, as it is here, or a frontend of your
choice. This example embeds its HTML in the Go binary.

## Keep user access consistent

There is one organizer, with separate conversations for each user. The example
authenticates the caller and binds the agent session to that identity. Both
button clicks and agent tool calls reach the same ownership checks in the task
service.

To try it, sign in as `bob` with `bob-demo` in a separate browser profile. Bob
cannot see Alice's tasks or complete them by asking the agent.

This is a local example with public demo passwords and in-memory data. Tasks
and conversations reset on restart. Your application supplies its own identity,
storage and access policy.

Services and agents still work independently. The app package gives you a way
to assemble them into something people can use, while keeping the service
operations at the centre.

[Read the app package documentation](https://github.com/micro/go-micro/tree/master/app)
or [run the tasks example](https://github.com/micro/go-micro/tree/master/examples/app).
