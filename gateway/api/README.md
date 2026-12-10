# HTTP gateway

`gateway/api` manages an HTTP listener and its lifecycle. The Micro CLI supplies
the service dashboard, HTTP-to-RPC routes and authentication through its handler
registrar. This package does not start MCP or automatically add CLI routes.

```go
gw, err := api.New(api.Options{
    Address: "127.0.0.1:8080",
    HandlerRegistrar: func(mux *http.ServeMux) error {
        mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
            w.WriteHeader(http.StatusOK)
        })
        return nil
    },
})
if err != nil {
    return err
}
return gw.Wait()
```

Import `net/http` and `go-micro.dev/v6/gateway/api`. Your application owns the
handlers and their authentication policy.

Use `micro gateway` for the ready-made HTTP and MCP experience. See the
[gateway guide](https://go-micro.dev/docs/guides/cli-gateway.html).
