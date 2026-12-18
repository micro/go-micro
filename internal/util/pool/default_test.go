package pool

import (
	"errors"
	"runtime"
	"testing"
	"time"

	"go-micro.dev/v6/transport"
)

func testPool(t *testing.T, size int, ttl time.Duration) {
	// mock transport
	tr := transport.NewMemoryTransport()

	options := Options{
		TTL:       ttl,
		Size:      size,
		Transport: tr,
	}
	// zero pool
	p := newPool(options)

	// listen
	l, err := tr.Listen(":0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	// accept loop
	go func() {
		for {
			if err := l.Accept(func(s transport.Socket) {
				for {
					var msg transport.Message
					if err := s.Recv(&msg); err != nil {
						return
					}
					if err := s.Send(&msg); err != nil {
						return
					}
				}
			}); err != nil {
				return
			}
		}
	}()

	for i := 0; i < 10; i++ {
		// get a conn
		c, err := p.Get(l.Addr())
		if err != nil {
			t.Fatal(err)
		}

		msg := &transport.Message{
			Body: []byte(`hello world`),
		}

		if err := c.Send(msg); err != nil {
			t.Fatal(err)
		}

		var rcv transport.Message

		if err := c.Recv(&rcv); err != nil {
			t.Fatal(err)
		}

		if string(rcv.Body) != string(msg.Body) {
			t.Fatalf("got %v, expected %v", rcv.Body, msg.Body)
		}

		// release the conn
		p.Release(c, nil)

		p.mu.Lock()
		if i := len(p.conns[l.Addr()]); i > size {
			p.mu.Unlock()
			t.Fatalf("pool size %d is greater than expected %d", i, size)
		}
		p.mu.Unlock()
	}
}

func TestClientPool(t *testing.T) {
	testPool(t, 0, time.Minute)
	testPool(t, 2, time.Minute)
}

type stubClient struct {
	addr    string
	closeFn func() error
}

func (s *stubClient) Recv(*transport.Message) error { return nil }
func (s *stubClient) Send(*transport.Message) error { return nil }
func (s *stubClient) Local() string                 { return s.addr }
func (s *stubClient) Remote() string                { return s.addr }
func (s *stubClient) Close() error {
	if s.closeFn != nil {
		return s.closeFn()
	}
	return nil
}

type stubTransport struct {
	closeFn func() error
}

func (s *stubTransport) Init(...transport.Option) error                  { return nil }
func (s *stubTransport) Options() transport.Options                      { return transport.Options{} }
func (s *stubTransport) Listen(string, ...transport.ListenOption) (transport.Listener, error) {
	return nil, nil
}
func (s *stubTransport) String() string { return "stub" }
func (s *stubTransport) Dial(addr string, _ ...transport.DialOption) (transport.Client, error) {
	return &stubClient{addr: addr, closeFn: s.closeFn}, nil
}

func TestGetExpiredConnCloseErrorReturnsFreshConn(t *testing.T) {
	tr := &stubTransport{
		closeFn: func() error { return errors.New("close failed") },
	}
	p := newPool(Options{
		TTL:          5 * time.Millisecond,
		Size:         2,
		CloseTimeout: time.Second,
		Transport:    tr,
	})

	c1, err := p.Get("127.0.0.1:9000")
	if err != nil {
		t.Fatalf("initial Get: %v", err)
	}
	if err := p.Release(c1, nil); err != nil {
		t.Fatalf("Release: %v", err)
	}

	time.Sleep(15 * time.Millisecond)

	c2, err := p.Get("127.0.0.1:9000")
	if err != nil {
		t.Fatalf("expected nil error when dialing fresh conn after expired close failure, got %v", err)
	}
	if c2 == nil {
		t.Fatal("expected non-nil fresh connection")
	}
	if c2.Id() == c1.Id() {
		t.Fatal("expected a newly dialed connection, got expired connection")
	}
}

func TestPoolConnCloseTimeoutDoesNotLeakGoroutine(t *testing.T) {
	release := make(chan struct{})
	const n = 20
	base := runtime.NumGoroutine()

	for i := 0; i < n; i++ {
		pc := &poolConn{
			Client: &stubClient{
				addr: "127.0.0.1:9001",
				closeFn: func() error {
					<-release
					return nil
				},
			},
			closeTimeout: 5 * time.Millisecond,
		}
		if err := pc.close(); err == nil {
			t.Fatal("expected close timeout error")
		}
	}

	close(release)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if runtime.NumGoroutine() < base+n {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("close goroutines leaked after timeout: baseline=%d current=%d", base, runtime.NumGoroutine())
}
