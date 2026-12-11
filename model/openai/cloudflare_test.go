package openai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"go-micro.dev/v6/model"
)

// Exercise the documented Workers AI prefix through both public chat paths.
func TestCloudflareEndpoint(t *testing.T) {
	for _, streaming := range []bool{false, true} {
		t.Run(fmt.Sprint(streaming), func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/client/v4/accounts/account/ai/v1/chat/completions" {
					t.Errorf("path = %s", r.URL.Path)
				}
				if r.Header.Get("Authorization") != "Bearer token" {
					t.Error("missing API token")
				}
				var req struct {
					Model  string `json:"model"`
					Stream bool   `json:"stream"`
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
				}
				if req.Model != "@cf/meta/llama-3.1-8b-instruct" || req.Stream != streaming {
					t.Errorf("unexpected request: %+v", req)
				}
				if streaming {
					fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"hello\"}}]}\n\ndata: [DONE]\n\n")
				} else {
					fmt.Fprint(w, `{"choices":[{"message":{"content":"hello"}}]}`)
				}
			}))
			defer s.Close()
			p := NewProvider(model.WithAPIKey("token"), model.WithBaseURL(s.URL+"/client/v4/accounts/account/ai"), model.WithModel("@cf/meta/llama-3.1-8b-instruct"))
			req := &model.Request{Prompt: "hello"}
			if !streaming {
				resp, err := p.Generate(context.Background(), req)
				if err != nil {
					t.Fatal(err)
				}
				if resp.Reply != "hello" {
					t.Fatal(resp.Reply)
				}
				return
			}
			stream, err := p.Stream(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			defer stream.Close()
			resp, err := stream.Recv()
			if err != nil {
				t.Fatal(err)
			}
			if resp.Reply != "hello" {
				t.Fatal(resp.Reply)
			}
			if _, err := stream.Recv(); err != io.EOF {
				t.Fatalf("expected EOF, got %v", err)
			}
		})
	}
}
