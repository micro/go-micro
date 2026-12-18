---
title: "Gateway"
description: "Connect existing services to applications over HTTP and to agents over MCP."
---

The gateway connects running services to HTTP applications and MCP agents.
You do not need a Go Micro agent or a model API key to use it.
It does not start your services.

## Connect Go Micro services

Start your services, then run:

```sh
micro gateway --address 127.0.0.1:8080 \
  --mcp-address 127.0.0.1:3000
```

Point a Streamable HTTP MCP client at `http://127.0.0.1:3000/mcp`.
The gateway discovers service endpoints and builds the tool catalog automatically.
You do not need to declare each tool. See the [Claude Code walkthrough](services-with-claude-code.md)
for a complete service-to-agent example, or [test the tool with the Python MCP SDK](mcp-python-client.md)
without a model.

The gateway and services must use the same registry. The default is mDNS;
separate local processes can discover each other where multicast is available.
Across containers or hosts, configure a shared registry such as NATS.
An in-memory registry cannot discover services in another process.
See [service discovery](../services.md#discovery).

The HTTP dashboard is at `http://127.0.0.1:8080`. For a running `notes` service:

```sh
curl http://127.0.0.1:8080/api/notes/Notes/List \
  -H 'Content-Type: application/json' -d '{}'
```

## Choose which tools to expose

By default MCP exposes all discovered service endpoints. To restrict the catalog,
repeat `--mcp-tool` with exact tool names:

```sh
micro gateway --address 127.0.0.1:8080 \
  --mcp-address 127.0.0.1:3000 \
  --mcp-tool notes.Notes.List
```

This restricts MCP, not the separate HTTP API. In v6.18.0, the default catalog
can include framework registry, storage and broker operations. In the current
source version, these operations are excluded unless you pass
`--mcp-framework-tools`; when an auth provider is configured, they require
`micro:admin`. Use an explicit tool allowlist on either version.

## Connect existing gRPC services

A gRPC service does not need to use Go Micro. Enable server reflection on it,
then supply its address:

```sh
micro --registry memory gateway --address 127.0.0.1:8080 \
  --mcp-address 127.0.0.1:3000 \
  --mcp-grpc billing=127.0.0.1:50051 --mcp-grpc-insecure
```

`--mcp-grpc` is repeatable and uses TLS by default. The example explicitly uses
plaintext for a local server. These flags and the framework-tool opt-in require
the current source version until the next release.

Only unary RPCs are exposed. Tools are named
`<name>.<protobuf_service_with_underscores>.<method>`; for example,
`billing.billing_Billing.GetInvoice`. Reflection supplies the input schema.
Reflected tools are available through MCP, not the HTTP service dashboard.
Custom CAs, mTLS and upstream credentials can be supplied programmatically using
`mcp.ReflectedGRPCTarget.DialOptions`. Caller credentials are not automatically
forwarded to external gRPC services.

There is no OpenAPI importer or upstream MCP server aggregation. For a different
backend, implement the [Resolver interface](https://pkg.go.dev/go-micro.dev/v6/gateway/mcp#Resolver).

## Remote access

Loopback listeners are for clients on the same machine. Non-loopback CLI listeners
require authentication by default. Set `MICRO_AUTH_TOKEN` to supply a machine
bearer token, or use the generated token printed at startup. Configure the token
in your client's `Authorization: Bearer …` header and use HTTPS through a reverse
proxy. Keep the dashboard private if you only need to publish MCP.

`--auth` also enables authentication on loopback. `--no-auth` is an explicit
opt-out; do not use it for an unprotected public listener. See [MCP security](mcp-security.md)
for scoped tokens, rate limits and auditing. An MCP client must support bearer
headers; the gateway does not implement an OAuth authorization flow.

## Embed the gateway

For local development, add `mcp.WithMCP("127.0.0.1:3000")` to your service options.
The listener starts and stops with the service, and startup returns discovery or
bind errors. It exposes the service's registry, not just that one service.

For remote listeners, construct `mcp.NewServer` with `Registry`, `Address` and
`Auth` (or `AuthFunc`), then call `Serve` and `Stop`. Non-loopback listeners reject
missing authentication unless `AllowUnauthenticated` is explicitly set.
`FrameworkTools` opts into framework operations; `Tools` restricts the catalog.

`mcp.NewHandler(resolver, mcp.WithAuthFunc(check))` embeds a stateless JSON-RPC
handler in an existing HTTP server. It does not add the full server's sessions,
scopes, rate limits or audit policy; your resolver and HTTP middleware own those.
See the [package guide](https://github.com/micro/go-micro/blob/master/gateway/mcp/DOCUMENTATION.md).

Authenticated WebSocket clients must send the bearer token in the HTTP upgrade
header. A per-call `_token` alone no longer opens an authenticated connection.
