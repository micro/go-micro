---
title: "Apps"
params:
  docs_main: true
  exclude_search: false
---

An app runs services, agents and a web interface together. Services own your
application's capabilities; agents use those services as tools; the web interface
lets people interact with them.

The `app` package manages startup, shared discovery and shutdown. HTTP routes
remain explicit: including a service or agent does not automatically expose it
to the browser.

## Start with an app

The app starter currently requires the source CLI. From a
[Go Micro checkout](https://github.com/micro/go-micro):

```sh
go build -o micro ./cmd/micro
export MICRO_NEW_GO_MICRO_REPLACE="$PWD"
./micro new myapp --type app
cd myapp
../micro run
```

Open **http://127.0.0.1:8080**. The service works without a model; configure a
[model provider](guides/ai-provider-guide.md) to use the agent.

## Compose your application

Using an existing `tasks` service and `organizer` agent:

```go
application := app.New(
    app.Name("tasks"),
    app.Services(tasks),
    app.Agents(organizer),
)

mux := http.NewServeMux()
mux.Handle("/", http.FileServer(http.Dir("ui")))
mux.Handle("GET /api/tasks",
    web.Call[ListRequest, ListResponse](
        tasks.Client(), "tasks", "Tasks.List",
    ),
)
mux.Handle("POST /api/chat",
    web.Chat(agent.NewClient("organizer", tasks.Client())),
)
application.Init(app.Web(mux))

if err := application.Run(); err != nil {
    log.Fatal(err)
}
```

Import `app`, `web` and `agent` from `go-micro.dev/v6`, alongside `net/http` and
`log`. `ListRequest`, `ListResponse` and the task operations belong to your
service. The `ui` directory contains your frontend assets.

The app starts its services and agent before accepting HTTP requests. By default,
it uses an in-memory registry and broker, and serves HTTP on loopback. The browser
can call the routes you provide; the agent can use the services you assign to it.

See the [complete tasks app](https://github.com/micro/go-micro/tree/master/examples/app)
for the service, agent, UI, authentication and user sessions. Add authentication
and service permissions before exposing an application to other users.

## Choose the pieces you need

- **Apps** compose services, agents and a web interface in one process.
- **Agents** can also [run independently](agents.md#standalone-agent).
- **Services** can [run and communicate without an agent](quickstart.md).
- **The gateway** [exposes services to external agents through MCP](guides/cli-gateway.md).
