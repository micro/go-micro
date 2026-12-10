---
title: "Services for your existing agent"
date: 2026-12-09
description: "Use Go Micro's gateway to connect service operations to MCP agents, without adopting another agent runtime."
---

A service already knows how to do something: look up a customer, inspect a
release, or open a support ticket. An agent should be able to use that capability
without reimplementing it.

That is the gateway's job. Your services keep running where they are. Your
agent keeps its own model, interface and conversation history. Go Micro connects
the two through MCP.

## One catalog from running services

With your Go Micro services running, start the gateway:

```sh
micro gateway --address 127.0.0.1:8080 \
  --mcp-address 127.0.0.1:3000
```

Connect your MCP client to `http://127.0.0.1:3000/mcp`. The gateway uses the
service registry to discover endpoints and describe them as tools. You do not
need to define every tool again, run `micro chat`, or supply a model API key to
the gateway. The service and gateway must share a registry.

For a complete example, [connect the notes service to Claude Code](/docs/guides/services-with-claude-code.html).
The same service is still callable through Go Micro RPC and the gateway's HTTP
API. MCP adds another way to use it.

## Services outside Go Micro

The current source version adds a CLI option for gRPC servers that support
reflection:

```sh
micro --registry memory gateway --address 127.0.0.1:8080 \
  --mcp-address 127.0.0.1:3000 \
  --mcp-grpc billing=127.0.0.1:50051 --mcp-grpc-insecure
```

This local example uses plaintext explicitly; gRPC targets use TLS by default
in the CLI. Reflection provides the schema for unary methods. You can expose an
existing gRPC service without rewriting it as a Go Micro service.

This is not an importer for arbitrary HTTP APIs or a proxy for other MCP
servers. Those require a custom resolver today.

## Clearer boundaries

The gateway now exposes service tools by default. Framework operations on the
registry, storage and broker require an explicit `--mcp-framework-tools` opt-in.
Use `--mcp-tool` repeatedly when only selected operations should be available.
These changes require the current source version until the next release.

Remote CLI listeners require authentication by default. Embedded MCP servers
now reject an unauthenticated non-loopback listener unless explicitly allowed.
For local embedding, `mcp.WithMCP("127.0.0.1:3000")` starts and stops with the
service, and reports startup errors instead of leaving a failed listener in the
background. Applications previously using `WithMCP(":3000")` should bind locally
or construct an authenticated MCP server for remote access.

The [gateway guide](/docs/guides/cli-gateway.html) covers discovery, authentication,
tool selection and embedding. Services remain the building blocks; the gateway
makes them available to the agents you already use.
