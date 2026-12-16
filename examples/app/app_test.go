package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func startTestApp(t *testing.T, c config) string {
	t.Helper()
	c.Address = "127.0.0.1:0"
	c.Passwords = map[string]string{"alice": "alice-demo", "bob": "bob-demo"}
	a, err := newApplication(c)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.Stop(); err != nil {
			t.Error(err)
		}
	})
	return "http://alice:alice-demo@" + a.Options().Address
}

func request(t *testing.T, base, path, body string, want int) []byte {
	t.Helper()
	var rsp *http.Response
	var err error
	if body == "" {
		rsp, err = http.Get(base + path)
	} else {
		rsp, err = http.Post(base+path, "application/json", strings.NewReader(body))
	}
	if err != nil {
		t.Fatal(err)
	}
	defer rsp.Body.Close()
	b, err := io.ReadAll(rsp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if rsp.StatusCode != want {
		t.Fatalf("%s: status %d, want %d: %s", path, rsp.StatusCode, want, b)
	}
	return b
}

func TestBrowserAndAgentShareService(t *testing.T) {
	base := startTestApp(t, config{Demo: true})
	request(t, base, "/", "", 200)
	request(t, base, "/api/tasks", `{"title":"Created in UI"}`, 200)
	b := request(t, base, "/api/chat", `{"message":"list tasks"}`, 200)
	if !strings.Contains(string(b), "Created in UI") {
		t.Fatalf("agent cannot see UI task: %s", b)
	}
	request(t, base, "/api/chat", `{"message":"add task Created by agent"}`, 200)
	request(t, base, "/api/chat", `{"message":"complete task 1"}`, 200)
	b = request(t, base, "/api/tasks", "", 200)
	var list ListResponse
	if err := json.Unmarshal(b, &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Tasks) != 2 || !list.Tasks[0].Done || list.Tasks[1].Title != "Created by agent" {
		t.Fatalf("unexpected state: %s", b)
	}
	request(t, base, "/api/tasks/complete", `{"id":2}`, 200)
	request(t, base, "/api/tasks/complete", `{"id":999}`, 404)
	request(t, base, "/api/tasks", `{"title":"  "}`, 400)
	request(t, base, "/api/tasks", `{"title":"x","extra":true}`, 400)
	request(t, base, "/api/tasks", `{"title":"x"} {}`, 400)
	request(t, base, "/api/chat", `{"message":""}`, 400)
	r, err := http.NewRequest(http.MethodPost, base+"/api/tasks", strings.NewReader(`{"title":"Cross origin"}`))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Origin", "https://other.example")
	rsp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer rsp.Body.Close()
	if rsp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin write accepted: %d", rsp.StatusCode)
	}
}

// Exercises the real OpenAI provider against a local protocol fixture. No
// credentials or requests leave this machine. This is not live-model testing.
func TestOpenAIProviderUsesDiscoveredTaskTool(t *testing.T) {
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected provider path: %s", r.URL.Path)
		}
		var req struct {
			Tools []struct {
				Function struct {
					Name string `json:"name"`
				} `json:"function"`
			} `json:"tools"`
			Messages []struct {
				Role    string `json:"role"`
				Content any    `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			http.Error(w, "bad JSON", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if calls.Add(1) == 1 {
			found := false
			for _, tool := range req.Tools {
				if tool.Function.Name == "tasks_Tasks_Create" {
					found = true
				}
			}
			if !found {
				t.Error("provider did not receive discovered Tasks.Create schema")
			}
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":null,"tool_calls":[{"id":"call_1","type":"function","function":{"name":"tasks_Tasks_Create","arguments":"{\"title\":\"Created through OpenAI adapter\"}"}}]},"finish_reason":"tool_calls"}]}`)
		} else {
			found := false
			for _, m := range req.Messages {
				if m.Role == "tool" && strings.Contains(fmt.Sprint(m.Content), "Created through OpenAI adapter") {
					found = true
				}
			}
			if !found {
				t.Error("provider did not receive service result")
			}
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"Created your task."},"finish_reason":"stop"}]}`)
		}
	}))
	defer provider.Close()
	base := startTestApp(t, config{Provider: "openai", Model: "test-model", APIKey: "local-fixture", BaseURL: provider.URL})
	request(t, base, "/api/chat", `{"message":"Add a task"}`, 200)
	b := request(t, base, "/api/tasks", "", 200)
	if !strings.Contains(string(b), "Created through OpenAI adapter") {
		t.Fatalf("tool did not mutate service: %s", b)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected model/tool/model round trip, got %d calls", calls.Load())
	}
}
