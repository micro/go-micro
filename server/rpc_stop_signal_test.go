package server

import (
	"io"
	"testing"

	"go-micro.dev/v6/transport"
)

// eofSocket models the connection cleanup path without scheduling or network
// timing dependencies.
type eofSocket struct {
	transport.Socket
}

func (eofSocket) Recv(*transport.Message) error { return io.EOF }
func (eofSocket) Remote() string                { return "test" }
func (eofSocket) Close() error                  { return nil }

func TestServeConnDoesNotConsumeStopRequest(t *testing.T) {
	srv := NewRPCServer().(*rpcServer)

	// A queued stop request stands in for a concurrent sender. ServeConn
	// must leave it for the registrar, which alone sends the reply.
	srv.exit = make(chan chan error, 1)
	reply := make(chan error)
	srv.exit <- reply

	srv.ServeConn(eofSocket{})

	select {
	case got := <-srv.exit:
		if got != reply {
			t.Fatal("unexpected stop request")
		}
	default:
		t.Fatal("connection cleanup consumed the registrar's stop request")
	}
}
