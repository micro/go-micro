# MCP gateway

Expose running services as tools for MCP clients. The [gateway guide](https://go-micro.dev/docs/guides/cli-gateway.html)
covers the CLI, discovery, gRPC reflection and remote access.

## In a service

```go
svc := micro.NewService("notes",
    mcp.WithMCP("127.0.0.1:3000"),
)
```

Import `go-micro.dev/v6` and `go-micro.dev/v6/gateway/mcp`.
The embedded listener requires a nonempty loopback address; an empty address
is rejected at service startup. Use `NewServer` directly for stdio.

Register your handlers and run the service normally. Startup reports bind or
discovery failures; stopping the service stops MCP. The catalog includes service
endpoints in the same registry. Framework registry/store/broker tools are excluded.

## Separate server

```go
gateway, err := mcp.NewServer(mcp.Options{
    Registry: registry.DefaultRegistry,
    Address:  "127.0.0.1:3000",
})
if err != nil {
    return err
}
defer gateway.Stop()
return gateway.Serve()
```

For non-loopback listeners, supply `Auth` or `AuthFunc`. `AllowUnauthenticated`
is an explicit opt-out. `AuthFunc` authenticates requests; an `auth.Auth` provider
also supplies identities for tool scopes. Use TLS at your ingress.

- `Tools`: exact tool allowlist; empty means all discovered service tools.
- `FrameworkTools`: opt into registry/store/broker operations (`micro:admin` with Auth).
- `Scopes`, `RateLimit`, `CircuitBreaker`, `AuditFunc`: tool policy, including reflected tools.
- `ReflectedGRPCTargets`: external gRPC servers with reflection; unary methods only.
  Supply TLS/credentials through `DialOptions` (omitting these uses plaintext).
- `Context`: cancellation stops the HTTP listener and registry watcher.

HTTP clients use `/mcp`; WebSocket and legacy REST adapters also exist.
An empty `Address` selects stdio. Call `Stop` when finished to release discovery.

## Custom backends

Implement `Resolver`, or register tools with `NewManualResolver`, then mount
`NewHandler(resolver, WithAuthFunc(check))` in your HTTP server. This is a
stateless JSON-RPC handler, not the full server: authentication, authorization,
rate limits and lifecycle are owned by your application. The auth callback runs
before catalog and tool requests. It does not implement scoped authorization.

There is no OpenAPI importer or upstream MCP aggregation.
See [API reference](https://pkg.go.dev/go-micro.dev/v6/gateway/mcp) for options and interfaces.

Authenticated WebSocket clients must send the bearer token in the HTTP upgrade
header. A per-call `_token` alone no longer opens an authenticated connection.
