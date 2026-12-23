---
title: "Apps"
params:
  docs_main: true
  exclude_search: false
---

An app runs services, agents and a web interface together. Services own your
application's capabilities; agents use those services as tools; the web interface
lets people interact with them.

The `app` package manages startup, shared discovery and shutdown. By default it serves `ui` and provides HTTP routes
for the services and agents you include.

## Start with an app

Install the v6.19.0 CLI following [Getting started](quickstart.md). From a
new parent directory, with no local module replacement configured:

```sh
micro new myapp --type app
cd myapp
micro run
```

Open **http://127.0.0.1:8080**. The service works without a model; configure a
[model provider](guides/ai-provider-guide.md) to use the agent.
The [published-release verification](https://github.com/micro/go-micro/actions/runs/51286953997)
compiled this scaffold on Linux, macOS and Windows; browser runtime and live
model use were not part of that check.

## Compose your application

Using an existing `tasks` service and `helper` agent:

```go
application := app.New(
    app.Services(tasks),
    app.Agents(helper),
)

if err := application.Run(); err != nil {
    log.Fatal(err)
}
```

Put your frontend in `ui/index.html`. The default web address is
`http://127.0.0.1:8080`.

| Route | Purpose |
| --- | --- |
| `/` | Static files from `ui` |
| `POST /api/services/tasks/Tasks.List` | Call the tasks service with a JSON body |
| `POST /api/agents/helper` | Chat using `{"message":"..."}`; JSON or SSE response |

Routes are created for the included services and agents only. An agent with no
service selection gets the app's services as tools. Use `micro.AgentServices(...)`
to restrict it; an explicit empty selection grants no service tools. A standalone
agent instead discovers all services in its registry by default.

The app starts its components before accepting HTTP requests, with an in-memory
registry and broker. Set `app.Web(handler)` to replace the default web routes and
assets, or `app.Address(...)` to change the listen address. Custom routes can use
`web.Call` and `web.Chat`.

See the [complete tasks app](https://github.com/micro/go-micro/tree/v6.19.0/examples/app)
for the service, agent, UI, authentication and user sessions. Add authentication
and service permissions before exposing an application to other users.

## Choose the pieces you need

- **Apps** compose services, agents and a web interface in one process.
- **Agents** can also [run independently](agents.md#standalone-agent).
- **Services** can [run and communicate without an agent](quickstart.md).
- **The gateway** [exposes services to external agents through MCP](guides/cli-gateway.md).
