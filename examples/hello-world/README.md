# Hello World Example

A small Go Micro RPC service illustrating a typed handler.

**For a runnable first service, use the [v6.18.0 quickstart](https://go-micro.dev/docs/quickstart.html).**
This directory's standalone `go.mod` still requires v5 while `main.go` imports
v6. Its standalone run instructions are not verified with the current v6
checkout.

## What It Does

This example creates a basic RPC service that:
- Listens on port 8080
- Exposes a `Greeter.Hello` method
- Returns a greeting message
- Demonstrates both programmatic and HTTP access

## Run It

```bash
go run main.go
```

The program registers the handler and runs the service; it does not make
self-test calls.

## Test It

### Using curl

```bash
curl -X POST http://localhost:8080 \
  -H 'Content-Type: application/json' \
  -H 'Micro-Endpoint: Greeter.Hello' \
  -d '{"name": "Alice"}'
```

Expected response:
```json
{"message": "Hello Alice"}
```

### Using the micro CLI

```bash
micro call greeter Greeter.Hello '{"name": "Bob"}'
```

## Code Walkthrough

1. **Define types** - Request and Response structures
2. **Implement handler** - The `Greeter` service with `Hello` method
3. **Create service** - Using `micro.NewService()` with options
4. **Register handler** - Link the handler to the service
5. **Run service** - Start listening for requests

## Key Concepts

- **RPC Pattern**: Method signature `func(ctx, req, rsp) error`
- **Service Discovery**: Automatic registration
- **Multiple Transports**: Works over HTTP, gRPC, etc.
- **Type Safety**: Strongly typed requests/responses

## Next Steps

- Read the [Getting started guide](https://go-micro.dev/docs/quickstart.html) for a released service.
- See [first-agent](../first-agent/) for a source example with a scripted model.
- See [deployment](../deployment/) for a deployment example.
