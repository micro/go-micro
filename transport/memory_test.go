package transport

import (
	"os"
	"sync"
	"testing"
	"time"
)

func TestMemoryTransport(t *testing.T) {
	tr := NewMemoryTransport()

	// bind / listen
	l, err := tr.Listen("127.0.0.1:8080")
	if err != nil {
		t.Fatalf("Unexpected error listening %v", err)
	}
	defer l.Close()

	// accept
	go func() {
		if err := l.Accept(func(sock Socket) {
			for {
				var m Message
				if err := sock.Recv(&m); err != nil {
					return
				}
				if len(os.Getenv("IN_TRAVIS_CI")) == 0 {
					t.Logf("Server Received %s", string(m.Body))
				}
				if err := sock.Send(&Message{
					Body: []byte(`pong`),
				}); err != nil {
					return
				}
			}
		}); err != nil {
			t.Errorf("Unexpected error accepting %v", err)
		}
	}()

	// dial
	c, err := tr.Dial("127.0.0.1:8080")
	if err != nil {
		t.Fatalf("Unexpected error dialing %v", err)
	}
	defer c.Close()

	// send <=> receive
	for i := 0; i < 3; i++ {
		if err := c.Send(&Message{
			Body: []byte(`ping`),
		}); err != nil {
			return
		}
		var m Message
		if err := c.Recv(&m); err != nil {
			return
		}
		if len(os.Getenv("IN_TRAVIS_CI")) == 0 {
			t.Logf("Client Received %s", string(m.Body))
		}
	}
}

func TestListener(t *testing.T) {
	tr := NewMemoryTransport()

	// bind / listen on random port
	l, err := tr.Listen(":0")
	if err != nil {
		t.Fatalf("Unexpected error listening %v", err)
	}
	defer l.Close()

	// try again
	l2, err := tr.Listen(":0")
	if err != nil {
		t.Fatalf("Unexpected error listening %v", err)
	}
	defer l2.Close()

	// now make sure it still fails
	l3, err := tr.Listen(":8080")
	if err != nil {
		t.Fatalf("Unexpected error listening %v", err)
	}
	defer l3.Close()

	if _, err := tr.Listen(":8080"); err == nil {
		t.Fatal("Expected error binding to :8080 got nil")
	}
}

func TestMemorySocketCloseUnblocksRecv(t *testing.T) {
	tr := NewMemoryTransport()
	l, err := tr.Listen(":0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer l.Close()

	entered := make(chan struct{})
	recvErr := make(chan error, 1)
	go func() {
		_ = l.Accept(func(sock Socket) {
			close(entered)
			var m Message
			recvErr <- sock.Recv(&m)
		})
	}()

	c, err := tr.Dial(l.Addr())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	<-entered
	if err := c.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	select {
	case err := <-recvErr:
		if err == nil {
			t.Fatal("expected Recv to return an error after peer Close")
		}
	case <-time.After(time.Second):
		t.Fatal("Recv remained blocked after peer Close")
	}
}

func TestMemorySocketConcurrentClose(t *testing.T) {
	tr := NewMemoryTransport()
	l, err := tr.Listen(":0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer l.Close()

	socks := make(chan Socket, 1)
	go func() {
		_ = l.Accept(func(sock Socket) {
			socks <- sock
		})
	}()

	for i := 0; i < 50; i++ {
		c, err := tr.Dial(l.Addr())
		if err != nil {
			t.Fatalf("dial %d: %v", i, err)
		}
		s := <-socks

		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_ = c.Close()
		}()
		go func() {
			defer wg.Done()
			<-start
			_ = s.Close()
		}()
		close(start)
		wg.Wait()
	}
}
