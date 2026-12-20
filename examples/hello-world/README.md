# Hello World Example

A small Go Micro RPC service illustrating a typed handler. It needs no model
provider or API key.

This example uses the repository's v6 module. For a first service using a
published dependency instead, follow the [getting started guide](https://go-micro.dev/docs/quickstart.html).

## Run it

From the root of the repository checkout:

```bash
go run ./examples/hello-world
```

The service listens on port 8080, registers as `greeter`, and waits for RPC
requests. You can also run `go run .` from this example directory.

## Call it

In a second terminal with the micro CLI installed, on the same network with
multicast discovery enabled:

```bash
micro call greeter Greeter.Hello '{"name":"Alice"}'
```

Expected response:

```json
{"message":"Hello Alice"}
```

Press Ctrl-C in the service terminal to stop it. This is an RPC listener, not
a REST API; use a separate gateway for HTTP clients.

## Verify it

From the repository root:

```bash
go test ./examples/hello-world
```

The test uses an isolated memory registry and broker and a real loopback RPC
call, without provider credentials or multicast discovery.

## Next steps

- Read the [getting started guide](https://go-micro.dev/docs/quickstart.html) for a released service.
- See [first-agent](../first-agent/) for a source example with a scripted model.
- See [deployment](../deployment/) for a deployment example.
