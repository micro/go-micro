package web

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-micro.dev/v6/events"
)

func TestSSEBroadcaster_Basic(t *testing.T) {
	// Create broadcaster
	b := NewSSEBroadcaster()
	if err := b.Start(); err != nil {
		t.Fatalf("Failed to start broadcaster: %v", err)
	}
	defer b.Stop()

	// Create test server
	server := httptest.NewServer(b.Handler())
	defer server.Close()

	// Connect client
	resp, err := http.Get(server.URL)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer resp.Body.Close()

	// Check headers
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Expected Content-Type text/event-stream, got %s", ct)
	}

	// Read initial connection event
	reader := bufio.NewReader(resp.Body)
	line, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("Failed to read: %v", err)
	}
	if !strings.HasPrefix(line, "event: connected") {
		t.Errorf("Expected connected event, got: %s", line)
	}
}

func TestSSEBroadcaster_BroadcastEvent(t *testing.T) {
	b := NewSSEBroadcaster()
	if err := b.Start(); err != nil {
		t.Fatalf("Failed to start broadcaster: %v", err)
	}
	defer b.Stop()

	server := httptest.NewServer(b.Handler())
	defer server.Close()

	// Connect client
	resp, err := http.Get(server.URL)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer resp.Body.Close()

	// Wait for client to register
	time.Sleep(50 * time.Millisecond)

	// Broadcast an event
	testData := map[string]string{"message": "hello"}
	if err := b.BroadcastEvent("test", testData); err != nil {
		t.Fatalf("Failed to broadcast: %v", err)
	}

	// Read and verify
	reader := bufio.NewReader(resp.Body)

	// Skip connection event
	for i := 0; i < 3; i++ {
		reader.ReadString('\n')
	}

	// Read broadcast event
	line, _ := reader.ReadString('\n')
	if !strings.HasPrefix(line, "data:") {
		t.Errorf("Expected data line, got: %s", line)
	}

	// Parse the data
	dataStr := strings.TrimPrefix(line, "data: ")
	dataStr = strings.TrimSpace(dataStr)

	var event SSEEvent
	if err := json.Unmarshal([]byte(dataStr), &event); err != nil {
		t.Fatalf("Failed to parse event: %v", err)
	}

	if event.Event != "test" {
		t.Errorf("Expected event type 'test', got '%s'", event.Event)
	}
}

func TestSSEBroadcaster_ClientCount(t *testing.T) {
	b := NewSSEBroadcaster()
	if err := b.Start(); err != nil {
		t.Fatalf("Failed to start broadcaster: %v", err)
	}
	defer b.Stop()

	server := httptest.NewServer(b.Handler())
	defer server.Close()

	if count := b.ClientCount(); count != 0 {
		t.Errorf("Expected 0 clients, got %d", count)
	}

	// Connect a client
	resp, err := http.Get(server.URL)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}

	// Wait for registration
	time.Sleep(50 * time.Millisecond)

	if count := b.ClientCount(); count != 1 {
		t.Errorf("Expected 1 client, got %d", count)
	}

	resp.Body.Close()

	// Wait for unregistration
	time.Sleep(50 * time.Millisecond)

	if count := b.ClientCount(); count != 0 {
		t.Errorf("Expected 0 clients after disconnect, got %d", count)
	}
}

func TestSSEBroadcaster_StopDoesNotDeadlockHandler(t *testing.T) {
	b := NewSSEBroadcaster()
	if err := b.Start(); err != nil {
		t.Fatalf("Failed to start broadcaster: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/events", nil)
	rec := httptest.NewRecorder()
	handlerDone := make(chan struct{})
	go func() {
		defer close(handlerDone)
		b.Handler()(rec, req)
	}()

	// Wait until the client is registered.
	deadline := time.Now().Add(2 * time.Second)
	for b.ClientCount() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if b.ClientCount() != 1 {
		t.Fatalf("client did not register, count=%d", b.ClientCount())
	}

	// Stop closes client.send and exits b.run(); the handler must exit without
	// blocking on b.unregister.
	b.Stop()
	select {
	case <-handlerDone:
	case <-time.After(2 * time.Second):
		t.Fatal("connected SSE handler deadlocked after Stop")
	}

	// A new connection arriving after Stop must also return instead of blocking
	// on b.register.
	postDone := make(chan struct{})
	go func() {
		defer close(postDone)
		b.Handler()(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/events", nil))
	}()
	select {
	case <-postDone:
	case <-time.After(2 * time.Second):
		t.Fatal("post-Stop SSE handler deadlocked on register")
	}
}

type sseTestStream struct {
	events <-chan events.Event
}

func (s sseTestStream) Publish(string, interface{}, ...events.PublishOption) error {
	return nil
}

func (s sseTestStream) Consume(string, ...events.ConsumeOption) (<-chan events.Event, error) {
	return s.events, nil
}

func TestSSEBroadcaster_ClosedStream(t *testing.T) {
	input := make(chan events.Event, 1)
	b := NewSSEBroadcaster(WithStream(sseTestStream{events: input}))
	// Exercise the subscription worker without the broadcast loop draining
	// its queue. A closed source must not enqueue zero-value events.
	defer close(b.stopCh)
	if err := b.subscribeToTopic("test"); err != nil {
		t.Fatal(err)
	}

	input <- events.Event{Payload: []byte("last")}
	close(input)

	select {
	case got := <-b.broadcast:
		if string(got) != "last" {
			t.Fatalf("last event = %q, want last", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("last event was not forwarded")
	}

	select {
	case got := <-b.broadcast:
		t.Fatalf("unexpected broadcast after stream closed: %q", got)
	case <-time.After(100 * time.Millisecond):
		// No zero-value events were forwarded after channel closure.
	}
}

func readSSEFrame(t *testing.T, reader *bufio.Reader) string {
	t.Helper()
	var frame strings.Builder
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("failed reading SSE frame (partial=%q): %v", frame.String(), err)
		}
		frame.WriteString(line)
		if line == "\n" || line == "\r\n" {
			return frame.String()
		}
	}
}

func TestSSEBroadcaster_BroadcastTextStartingWithEOrD(t *testing.T) {
	b := NewSSEBroadcaster()
	if err := b.Start(); err != nil {
		t.Fatalf("Failed to start broadcaster: %v", err)
	}
	defer b.Stop()

	server := httptest.NewServer(b.Handler())
	defer server.Close()

	resp, err := http.Get(server.URL)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer resp.Body.Close()

	reader := bufio.NewReader(resp.Body)
	// Consume initial connected event.
	if initFrame := readSSEFrame(t, reader); !strings.HasPrefix(initFrame, "event: connected\n") {
		t.Fatalf("unexpected initial frame: %q", initFrame)
	}

	cases := []struct {
		payload string
		want    string
	}{
		{payload: "done", want: "data: done\n\n"},
		{payload: "error: something failed", want: "data: error: something failed\n\n"},
		{payload: "deploy complete", want: "data: deploy complete\n\n"},
		{payload: "line1\nline2", want: "data: line1\ndata: line2\n\n"},
		{payload: "event: ping\ndata: ok\n\n", want: "event: ping\ndata: ok\n\n"},
		{payload: "event: ping\r\ndata: ok\r\n\r\n", want: "event: ping\r\ndata: ok\r\n\r\n"},
		{payload: "data: ok\r\n\r\n", want: "data: ok\r\n\r\n"},
	}

	for _, tc := range cases {
		b.Broadcast([]byte(tc.payload))
		// Follow with a sentinel so an unframed payload without "\n\n" fails
		// loudly instead of hanging the reader forever.
		b.Broadcast([]byte("sentinel"))

		frame := readSSEFrame(t, reader)
		if frame != tc.want {
			t.Fatalf("Broadcast(%q) frame = %q, want %q", tc.payload, frame, tc.want)
		}
		if sentinel := readSSEFrame(t, reader); sentinel != "data: sentinel\n\n" {
			t.Fatalf("sentinel frame after %q = %q, want %q", tc.payload, sentinel, "data: sentinel\n\n")
		}
	}
}

func TestSSEBroadcaster_BroadcastHTMLMultiline(t *testing.T) {
	b := NewSSEBroadcaster()
	if err := b.Start(); err != nil {
		t.Fatalf("Failed to start broadcaster: %v", err)
	}
	defer b.Stop()

	server := httptest.NewServer(b.Handler())
	defer server.Close()

	resp, err := http.Get(server.URL)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer resp.Body.Close()

	reader := bufio.NewReader(resp.Body)
	if initFrame := readSSEFrame(t, reader); !strings.HasPrefix(initFrame, "event: connected\n") {
		t.Fatalf("unexpected initial frame: %q", initFrame)
	}

	b.BroadcastHTML("update", "<div>\n  <p>hi</p>\n</div>")

	got := readSSEFrame(t, reader)
	want := "event: update\ndata: <div>\ndata:   <p>hi</p>\ndata: </div>\n\n"
	if got != want {
		t.Fatalf("BroadcastHTML frame = %q, want %q", got, want)
	}
}
