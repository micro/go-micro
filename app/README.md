# App

Run services, agents and a web interface in one process. `app` owns composition
and lifecycle; `web` supplies HTTP routes and static asset handling.

With the current source CLI, generate a starter using `micro new myapp --type app`,
then run `micro run` inside `myapp` and open http://127.0.0.1:8080.
The service works without a model; configure a provider to use the agent.
See the [CLI instructions](../cmd/micro/cli) for source-version setup.

```go
application := app.New(
    app.Name("tasks"),
    app.Services(tasks),
    app.Agents(organizer),
)

mux := http.NewServeMux()
mux.Handle("GET /api/tasks",
    web.Call[ListRequest, ListResponse](tasks.Client(), "tasks", "Tasks.List"))
mux.Handle("POST /api/chat",
    web.Chat(agent.NewClient("organizer", tasks.Client())))
application.Init(app.Web(mux))

if err := application.Run(); err != nil {
    log.Fatal(err)
}
```

See [the runnable tasks app](../examples/app) for the service, agent and UI definitions, authentication and per-user sessions.

The app owns the broker connection until every service has stopped, including startup rollback. Services share broker handles whose connection lifecycle is managed by the app. It defaults to an in-memory registry and broker, starts services before serving HTTP, and hosts each agent as a service. `Registry` and `Broker` replace those defaults. Services and agents must be unstarted and owned by the app; agents must explicitly select their tools with `agent.Services(...)`. A supplied service keeps its other client/server settings. Agent RPC listeners bind to loopback; the default web address is `127.0.0.1:8080`.

`Run` waits for a signal, cancellation of the configured context, or `Stop`. `Start` and `Stop` support embedding. Startup failure stops components already started; shutdown drains HTTP requests for up to five seconds, then stops services in reverse order. A stopped app cannot be restarted. Configure it before starting; `Init` has no effect afterwards. The app configures services through their lifecycle registration hook without parsing command-line flags.

HTTP routes remain explicit. `web.Call` forwards JSON to a typed service operation; GET passes a zero-value request. `web.Chat` accepts `{"message":"..."}` and returns JSON, or SSE when the client requests `text/event-stream`. Streaming uses the existing agent client, including cancellation and tool events. Interactive approval responses are not supported by this HTTP adapter.

Authentication, authorization and session ownership belong to the application. Set trusted identity in request-context metadata and select a conversation with `agent.WithSession`. Use `WrapHandler` for RPC authorization, including agent endpoints: a session ID is not an access credential. Registering a service or agent does not expose it as a browser route or grant tool access.
