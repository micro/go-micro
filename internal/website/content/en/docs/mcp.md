---
title: "Model Context Protocol (MCP)"
description: "Expose services as tools for existing agents."
---

Go Micro's gateway exposes running service endpoints as MCP tools. Use your
existing agent and model provider; the gateway needs neither a model key nor
`micro chat`.

Start with the [gateway guide](/docs/guides/cli-gateway.html) for discovery,
existing gRPC services, tool selection and remote access. For a worked example,
[connect a service to Claude Code](/docs/guides/services-with-claude-code.html).

Use `/mcp` for Streamable HTTP clients. The full MCP server also supports stdio,
WebSocket at `/mcp/ws`, and legacy HTTP calls at `/mcp/tools` and `/mcp/call`.
The separate `NewHandler` API provides stateless JSON-RPC over HTTP.
