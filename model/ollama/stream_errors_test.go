package ollama

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-micro.dev/v6/model"
)

// drain reads a stream the way a caller does: replies until Recv reports the
// end of the stream, keeping any error other than io.EOF.
func drain(t *testing.T, stream model.Stream) (string, error) {
	t.Helper()

	var reply strings.Builder
	for {
		resp, err := stream.Recv()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return reply.String(), nil
			}
			return reply.String(), err
		}
		reply.WriteString(resp.Reply)
	}
}

// A generation that fails after it started sends an error frame instead of the
// next message. The caller has to see that error, otherwise a broken reply
// looks like a complete one.
func TestStreamRecvPropagatesNativeErrorFrame(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = io.WriteString(w, "{\"message\":{\"content\":\"partial\"},\"done\":false}\n")
		_, _ = io.WriteString(w, "{\"error\":\"model 'llama3.2' not found\"}\n")
	}))
	defer server.Close()

	p := NewProvider(model.WithBaseURL(server.URL))
	stream, err := p.Stream(context.Background(), &model.Request{Prompt: "hi"})
	if err != nil {
		t.Fatalf("Stream failed: %v", err)
	}
	defer stream.Close()

	reply, err := drain(t, stream)
	if reply != "partial" {
		t.Errorf("expected the partial reply before the failure, got %q", reply)
	}
	if err == nil {
		t.Fatal("Recv returned io.EOF for an error frame, so the caller sees a complete reply")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("expected the provider message in the error, got %v", err)
	}
}

// The OpenAI-compatible (cloud) endpoint reports failures the same way, inside
// an SSE event.
func TestStreamRecvPropagatesCloudErrorFrame(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"error\":{\"message\":\"upstream overloaded\"}}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	p := NewProvider(model.WithBaseURL(server.URL + "/ollama.com"))
	stream, err := p.Stream(context.Background(), &model.Request{Prompt: "hi"})
	if err != nil {
		t.Fatalf("Stream failed: %v", err)
	}
	defer stream.Close()

	reply, err := drain(t, stream)
	if reply != "partial" {
		t.Errorf("expected the partial reply before the failure, got %q", reply)
	}
	if err == nil {
		t.Fatal("Recv returned io.EOF for an error frame, so the caller sees a complete reply")
	}
	if !strings.Contains(err.Error(), "overloaded") {
		t.Errorf("expected the provider message in the error, got %v", err)
	}
}
