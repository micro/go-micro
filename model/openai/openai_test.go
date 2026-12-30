package openai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go-micro.dev/v6/model"
)

func TestProvider_String(t *testing.T) {
	p := NewProvider()
	if p.String() != "openai" {
		t.Errorf("Expected provider name 'openai', got '%s'", p.String())
	}
}

func TestProvider_Init(t *testing.T) {
	p := NewProvider()

	err := p.Init(
		model.WithModel("test-model"),
		model.WithAPIKey("test-key"),
		model.WithBaseURL("https://test.com"),
	)

	if err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	opts := p.Options()
	if opts.Model != "test-model" {
		t.Errorf("Expected model 'test-model', got '%s'", opts.Model)
	}
	if opts.APIKey != "test-key" {
		t.Errorf("Expected API key 'test-key', got '%s'", opts.APIKey)
	}
	if opts.BaseURL != "https://test.com" {
		t.Errorf("Expected base URL 'https://test.com', got '%s'", opts.BaseURL)
	}
}

func TestProvider_Options(t *testing.T) {
	p := NewProvider(
		model.WithModel("custom-model"),
		model.WithAPIKey("my-key"),
	)

	opts := p.Options()
	if opts.Model != "custom-model" {
		t.Errorf("Expected model 'custom-model', got '%s'", opts.Model)
	}
	if opts.APIKey != "my-key" {
		t.Errorf("Expected API key 'my-key', got '%s'", opts.APIKey)
	}
}

func TestProvider_Defaults(t *testing.T) {
	p := NewProvider()

	opts := p.Options()
	if opts.Model != DefaultModel {
		t.Errorf("Expected default model %q, got '%s'", DefaultModel, opts.Model)
	}
	if got := p.requestOptions().Effort; got != "none" {
		t.Errorf("Expected reasoning effort 'none' for the default model, got %q", got)
	}
	if opts.BaseURL != "https://api.openai.com" {
		t.Errorf("Expected default base URL 'https://api.openai.com', got '%s'", opts.BaseURL)
	}
}

func TestProvider_Generate_NoAPIKey(t *testing.T) {
	p := NewProvider()

	req := &model.Request{
		Prompt:       "Hello",
		SystemPrompt: "You are helpful",
	}

	_, err := p.Generate(context.Background(), req)
	if err == nil {
		t.Error("Expected error when API key is missing, got nil")
	}
}

func TestProvider_GenerateReasoningEffort(t *testing.T) {
	var body map[string]any
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"done"}}]}`))
	}))
	defer ts.Close()

	p := NewProvider(model.WithAPIKey("test-key"), model.WithBaseURL(ts.URL), model.WithEffort("high"))
	if _, err := p.Generate(context.Background(), &model.Request{Prompt: "Hello"}); err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	if got := body["reasoning_effort"]; got != "high" {
		t.Fatalf("reasoning_effort = %v, want high", got)
	}
}

func TestProvider_Stream(t *testing.T) {
	var sawStream bool
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("path = %s, want /v1/chat/completions", r.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		sawStream, _ = body["stream"].(bool)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"hel\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"lo\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer ts.Close()

	p := NewProvider(model.WithAPIKey("test-key"), model.WithBaseURL(ts.URL))
	stream, err := p.Stream(context.Background(), &model.Request{Prompt: "Hello"})
	if err != nil {
		t.Fatalf("Stream returned error: %v", err)
	}
	defer stream.Close()
	if !sawStream {
		t.Fatal("stream request did not set stream=true")
	}

	first, err := stream.Recv()
	if err != nil || first.Reply != "hel" {
		t.Fatalf("first chunk = %#v, %v; want hel", first, err)
	}
	second, err := stream.Recv()
	if err != nil || second.Reply != "lo" {
		t.Fatalf("second chunk = %#v, %v; want lo", second, err)
	}
	if _, err := stream.Recv(); !errors.Is(err, io.EOF) {
		t.Fatalf("final error = %v, want EOF", err)
	}
}

func TestProvider_StreamPropagatesMalformedChunk(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {bad json}\n\n"))
	}))
	defer ts.Close()

	p := NewProvider(model.WithAPIKey("test-key"), model.WithBaseURL(ts.URL))
	stream, err := p.Stream(context.Background(), &model.Request{Prompt: "Hello"})
	if err != nil {
		t.Fatalf("Stream returned error: %v", err)
	}
	defer stream.Close()

	if _, err := stream.Recv(); err == nil {
		t.Fatal("Recv returned nil error for malformed chunk")
	}
}

func TestProvider_StreamCloseReleasesResponse(t *testing.T) {
	released := make(chan struct{})
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"hel\"}}]}\n\n"))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		<-r.Context().Done()
		close(released)
	}))
	defer ts.Close()

	p := NewProvider(model.WithAPIKey("test-key"), model.WithBaseURL(ts.URL))
	stream, err := p.Stream(context.Background(), &model.Request{Prompt: "Hello"})
	if err != nil {
		t.Fatalf("Stream returned error: %v", err)
	}
	first, err := stream.Recv()
	if err != nil || first.Reply != "hel" {
		t.Fatalf("first chunk = %#v, %v; want hel", first, err)
	}
	if err := stream.Close(); err != nil {
		t.Fatalf("Close returned error: %v", err)
	}

	select {
	case <-released:
	case <-time.After(time.Second):
		t.Fatal("server did not observe closed stream request")
	}
}

func TestProvider_ImageRegistration(t *testing.T) {
	ig := model.NewImage("openai", model.WithAPIKey("test"))
	if ig == nil {
		t.Fatal("model.NewImage('openai') returned nil — image provider not registered")
	}
	if ig.String() != "openai" {
		t.Errorf("Expected 'openai', got '%s'", ig.String())
	}
}

func TestProvider_GenerateImage_NoAPIKey(t *testing.T) {
	p := NewProvider()
	_, err := p.GenerateImage(context.Background(), &model.ImageRequest{Prompt: "a cat"})
	if err == nil {
		t.Error("Expected error when API key is missing, got nil")
	}
}

func TestProvider_ImplementsImageModel(t *testing.T) {
	var _ model.ImageModel = (*Provider)(nil)
}

func TestProvider_GenerateImageDefaultModel(t *testing.T) {
	var body map[string]any
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"b64_json":"aGk="}]}`))
	}))
	defer ts.Close()

	p := NewProvider(model.WithAPIKey("test-key"), model.WithBaseURL(ts.URL))
	if _, err := p.GenerateImage(context.Background(), &model.ImageRequest{Prompt: "a cat"}); err != nil {
		t.Fatalf("GenerateImage failed: %v", err)
	}
	// gpt-image-1 is shut down on 2026-10-23.
	if body["model"] != "gpt-image-2" {
		t.Errorf("Expected default image model 'gpt-image-2', got %v", body["model"])
	}
}

func TestGenerateImageCompatibleEndpoint(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  int
		data    string
		want    []model.Image
		wantErr string
	}{
		{
			name: "success", status: http.StatusOK,
			data: `{"data":[{"url":"https://example.com/a"},{"b64_json":"aGk="}]}`,
			want: []model.Image{{URL: "https://example.com/a"}, {Base64: "aGk="}},
		},
		{
			name: "partial", status: http.StatusOK,
			data:    `{"data":[{"url":"https://example.com/a"},{"error":{"code":"1027","message":"image withheld"}}]}`,
			want:    []model.Image{{URL: "https://example.com/a"}},
			wantErr: "image 2 (1027): image withheld",
		},
		{
			name: "failed entries", status: http.StatusOK,
			data:    `{"data":[{"error":{"code":"1001","message":"timed out"}}]}`,
			wantErr: "image 1 (1001): timed out",
		},
		{
			name: "failed request", status: http.StatusUnprocessableEntity,
			data: `{"type":"error","error":{"type":"unprocessable_entity_error","http_code":"422","message":"no image generated (1027)"},
				"data":[{"error":{"code":"1027","message":"image withheld"}}],"request_id":"demo"}`,
			wantErr: "no image generated (1027)",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodPost || r.URL.Path != "/v1/images/generations" || r.Header.Get("Authorization") != "Bearer test" {
					t.Errorf("unexpected request method, path or authorization: %s %s", r.Method, r.URL.Path)
				}
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if body["model"] != "MiniMax-H3-Image" || body["prompt"] != "a lighthouse" || body["n"] != float64(2) || body["output_format"] != "webp" {
					t.Errorf("unexpected body: %v", body)
				}
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.data)
			}))
			defer server.Close()
			provider := model.NewImage("openai", model.WithBaseURL(server.URL), model.WithAPIKey("test"))
			resp, err := provider.GenerateImage(context.Background(), &model.ImageRequest{Prompt: "a lighthouse", Model: "MiniMax-H3-Image", N: 2, OutputFormat: "webp"})
			if tc.wantErr == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Errorf("error = %v, want %q", err, tc.wantErr)
			}
			if tc.want == nil {
				if resp != nil {
					t.Errorf("unexpected response: %+v", resp)
				}
			} else if resp == nil || !slices.Equal(resp.Images, tc.want) {
				t.Errorf("response = %+v, want images %+v", resp, tc.want)
			}
			if got := calls.Load(); got != 1 {
				t.Errorf("got %d requests, want 1", got)
			}
		})
	}
}

func TestProvider_RequestOptionsKeepsChosenEffortAndModel(t *testing.T) {
	if got := NewProvider(model.WithEffort("high")).requestOptions().Effort; got != "high" {
		t.Errorf("Expected chosen effort 'high' to be kept, got %q", got)
	}
	if got := NewProvider(model.WithModel("gpt-5.4")).requestOptions().Effort; got != "" {
		t.Errorf("Expected no effort for a model the caller chose, got %q", got)
	}
}

func TestUseCompletionTokens(t *testing.T) {
	req := map[string]any{"model": DefaultModel, "max_tokens": 100}
	useCompletionTokens(req)
	if _, ok := req["max_tokens"]; ok || req["max_completion_tokens"] != 100 {
		t.Errorf("default model: got %v", req)
	}
	other := map[string]any{"model": "gpt-5.4", "max_tokens": 100}
	useCompletionTokens(other)
	if other["max_tokens"] != 100 {
		t.Errorf("other model should keep max_tokens: got %v", other)
	}
}
