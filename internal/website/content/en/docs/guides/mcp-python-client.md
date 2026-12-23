---
title: "Test your MCP tools with Python"
description: "Call a Go Micro service through the official MCP Python SDK, without a model or agent."
---

Before connecting an agent, check that an MCP client can discover and call
your service. This separates service and gateway problems from model behavior.

Use the released CLI from the service quickstart and the official MCP Python
SDK 1.30.0. No model or model credentials are required. The exact SDK
walkthrough was verified with v6.18.0, as documented below; it has not yet
been repeated against v6.19.0.

## Run a service

Follow the [service quickstart](../quickstart.md), including its **Write a
service** section, to start the `notes` service with the released CLI. Leave
the service running. From another terminal, check that discovery and RPC work:

```sh
micro call notes Notes.List '{}'
```

You should see the notes "Review the release" and "Update the documentation".
If the call fails, fix service discovery before adding MCP. All Go Micro
processes must use the same registry.

## Start an authenticated gateway

In another terminal, start the gateway with only the notes tool exposed:

```sh
micro gateway --address 127.0.0.1:8080 \
  --mcp-address 127.0.0.1:3000 \
  --mcp-tool notes.Notes.List \
  --auth --auth-token local-test-token
```

Leave this process running. The token is intentionally a disposable local
example, not a production secret. The HTTP API and MCP listener both require
the token. The tool filter restricts MCP, not the separate HTTP API.

## Call the service with the SDK

In a third terminal, create an isolated Python environment (Python 3.10 or
newer):

```sh
python3 -m venv .venv
. .venv/bin/activate
python -m pip install 'mcp==1.30.0'
```

Save this as `check_mcp.py`:

```python
import asyncio

import httpx
from mcp import ClientSession
from mcp.client.streamable_http import streamable_http_client


async def main():
    async with httpx.AsyncClient(
        headers={"Authorization": "Bearer local-test-token"},
        timeout=10.0,
    ) as http:
        async with streamable_http_client(
            "http://127.0.0.1:3000/mcp", http_client=http
        ) as (read, write, _):
            async with ClientSession(read, write) as session:
                await session.initialize()
                listed = await session.list_tools()
                assert [tool.name for tool in listed.tools] == [
                    "notes.Notes.List"
                ], listed
                response = await session.call_tool("notes.Notes.List", {})
                assert not response.isError, response
                assert "Review the release" in response.model_dump_json()
                print(response.model_dump_json(indent=2))


asyncio.run(asyncio.wait_for(main(), timeout=60))
```

Run it:

```sh
python check_mcp.py
```

The script initializes an MCP session, verifies the tool allowlist, calls the
service and prints the result. The result should contain the same notes as the
direct RPC call. This is a real service operation, not a model-generated answer.

## Troubleshoot and stop

- Connection refused: check the gateway is listening on port 3000.
- HTTP 401: check that the bearer token matches the gateway's token.
- Missing tool: check the service name, endpoint and shared registry with
  `micro call` again.
- Timeout: verify the service is still running and reachable.

When finished, stop the gateway and service with Ctrl-C in their respective
terminals. Run `deactivate` to leave the Python environment.

## Next steps

Connect a real agent using the [Claude Code guide](services-with-claude-code.md),
or see the [gateway reference](cli-gateway.md) for other transports and remote
access. For non-local use, configure a strong secret and HTTPS instead of the
disposable token above.

**Verification:** the [17 December 2026 published-release diagnostic](https://github.com/micro/go-micro/actions/runs/49967652144)
used the checksum-verified Linux/amd64 v6.18.0 archive, the downloaded v6.18.0
module and the same SDK version. It exercised authenticated Streamable HTTP
initialize/list/call with the notes service, NATS discovery and listener
shutdown. The [18 December 2026 follow-up](https://github.com/micro/go-micro/actions/runs/50270187010/job/155050274214)
also ran the exact Python code block above against the published archive and
real Notes RPC with NATS discovery. Neither run used a live model or native
macOS/Windows execution.
