package mcp

import (
	"fmt"
	"net"
	"sync"

	"go-micro.dev/v6/service"
)

// WithMCP serves this service's registry over MCP on a loopback address.
// The address must be nonempty. Startup reports bind/discovery errors;
// stopping the service stops MCP.
// For an authenticated remote listener, use NewServer with Auth configured.
func WithMCP(address string) service.Option {
	return func(o *service.Options) {
		var mu sync.Mutex
		var gateway *Server
		var listener net.Listener
		o.AfterStart = append(o.AfterStart, func() error {
			if address == "" {
				return fmt.Errorf("MCP listener address is required")
			}
			mu.Lock()
			defer mu.Unlock()
			g, err := NewServer(Options{Address: address, Registry: o.Registry, Client: o.Client, Context: o.Context})
			if err != nil {
				return err
			}
			listener, err = net.Listen("tcp", address)
			if err != nil {
				_ = g.Stop()
				return err
			}
			gateway = g
			go func() {
				if err := g.serveListener(listener); err != nil {
					g.opts.Logger.Printf("[mcp] serve: %v", err)
				}
			}()
			return nil
		})
		o.BeforeStop = append(o.BeforeStop, func() error {
			mu.Lock()
			defer mu.Unlock()
			if gateway != nil {
				err := gateway.Stop()
				_ = listener.Close()
				return err
			}
			return nil
		})
	}
}
