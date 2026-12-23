# Examples wayfinding

Start with the published service quickstart, then choose a repository example
by goal. Repository examples use a source checkout, not a released dependency;
run the root-relative `go run ./examples/...` commands from the checkout root.
Mock-model examples do not require provider credentials.

## Pick by goal

| Goal | Start here | Run or verify | Then try |
|------|------------|---------------|----------|
| Run a first service | [Getting started](https://go-micro.dev/docs/quickstart.html) | Follow the v6.19.0 install and RPC steps | [`first-agent`](./first-agent/) |
| Run the smallest no-secret agent | [`first-agent`](./first-agent/) | `go run ./examples/first-agent` | [`agent-demo`](./agent-demo/) for a larger service-backed agent |
| Prove the maintained 0→hero path | [`support`](./support/) | `go run ./examples/support` and `go test ./examples/support` | [`zero-to-hero` guide](../internal/website/content/en/docs/guides/zero-to-hero.md) |
| See planning and delegation | [`agent-plan-delegate`](./agent-plan-delegate/) | `go run ./examples/agent-plan-delegate` | [`plan-delegate` guide](../internal/website/content/en/docs/guides/plan-delegate.md) |
| Expose services through MCP | [`mcp/hello`](./mcp/hello/) | follow [`mcp`](./mcp/) setup | [`mcp/crud`](./mcp/crud/) and [`mcp/workflow`](./mcp/workflow/) |
| Try a paid tool with x402 | [`agent-x402-buyer`](./agent-x402-buyer/) | `go run ./examples/agent-x402-buyer` | [`Payments (x402)` guide](../internal/website/content/en/docs/guides/x402-payments.md) |
| Try A2A or gRPC interop next | [`agent-demo`](./agent-demo/) plus gateway docs | run the example, then use the gateway docs | [`grpc`](./grpc/) and [`grpc-interop`](./grpc-interop/) |
| Call a service with grpcurl | [`grpc`](./grpc/) | `grpcurl -plaintext localhost:8080 list` then `grpcurl -plaintext -d '{"name":"World"}' localhost:8080 helloworld.Say.Hello` | [`grpc-interop`](./grpc-interop/) |

## Recommended adoption path

1. **First service:** follow [Getting started](https://go-micro.dev/docs/quickstart.html)
   to install the published CLI and call a service over RPC without a model.
2. **First agent:** run [`first-agent`](./first-agent/) with
   `go run ./examples/first-agent`; it uses a deterministic mock model and needs
   no provider key.
3. **0→hero reference:** run [`support`](./support/) with
   `go run ./examples/support`; it keeps typed services, an agent chat loop, an
   approval gate in one maintained example.
4. **Interop next:** use [`mcp/hello`](./mcp/hello/), [`mcp/crud`](./mcp/crud/),
   and [`mcp/workflow`](./mcp/workflow/) when you are ready to expose tools to
   external AI clients.
5. **Paid tools:** run [`agent-x402-buyer`](./agent-x402-buyer/) to see an
   agent pay a local x402-protected tool with a mock facilitator and budget.

## CLI wayfinding

The installed CLI prints the same path:

```bash
micro examples
micro agent demo
micro zero-to-hero
```

Keep this file, [`README.md`](../README.md), and the `micro examples` output in
sync so new developers can find `examples/first-agent` and `examples/support`
from one documented path.
