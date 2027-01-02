package agent

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"go-micro.dev/v6/client"
	codecBytes "go-micro.dev/v6/codec/bytes"
	"go-micro.dev/v6/model"
	"go-micro.dev/v6/registry"
)

func TestDelegateServiceScope(t *testing.T) {
	reg := registry.NewMemoryRegistry()
	for _, name := range []string{"allowed", "private"} {
		if err := reg.Register(&registry.Service{Name: name, Version: "1", Nodes: []*registry.Node{{Id: name, Address: "127.0.0.1:1"}}, Endpoints: []*registry.Endpoint{{Name: "Service.Read"}}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name  string
		opts  []Option
		count int
	}{
		{"unrestricted", nil, 2},
		{"restricted", []Option{Services("allowed")}, 1},
		{"explicit empty", []Option{Services()}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			fakeGen = func(ctx context.Context, opts model.Options, req *model.Request) (*model.Response, error) {
				calls++
				if len(req.Tools) != tc.count {
					t.Errorf("sub-agent tools = %v, want %d", req.Tools, tc.count)
				}
				if tc.count == 1 && !strings.HasPrefix(req.Tools[0].OriginalName, "allowed.") {
					t.Errorf("unexpected tool: %v", req.Tools[0])
				}
				return &model.Response{Reply: "done"}, nil
			}
			defer func() { fakeGen = nil }()
			a := newTestAgent(append([]Option{Name("parent"), WithRegistry(reg)}, tc.opts...)...)
			res := a.handleDelegate(context.Background(), model.ToolCall{ID: "delegate", Input: map[string]any{"task": "read"}})
			if calls != 1 {
				t.Fatalf("model calls = %d; result: %+v", calls, res)
			}
		})
	}
}

func TestDelegateRejectsOutOfScopeTarget(t *testing.T) {
	a := newTestAgent(Services("allowed"))
	for _, target := range []string{"private"} {
		res := a.handleDelegate(context.Background(), model.ToolCall{ID: target, Input: map[string]any{"task": "read", "to": target}})
		if !strings.Contains(res.Content, "outside the agent's service scope") {
			t.Fatalf("target %q was not refused: %+v", target, res)
		}
	}
}

// A local delegate has isolated history, but calls the same services under
// the parent's middleware. A wrapper can stop a call before RPC dispatch.
func TestLocalDelegateToolWrappers(t *testing.T) {
	reg := registry.NewMemoryRegistry()
	if err := reg.Register(&registry.Service{
		Name: "files", Version: "1",
		Nodes:     []*registry.Node{{Id: "files", Address: "127.0.0.1:1"}},
		Endpoints: []*registry.Endpoint{{Name: "Service.Write"}},
	}); err != nil {
		t.Fatal(err)
	}
	var order []string
	observe := func(next model.ToolHandler) model.ToolHandler {
		return func(ctx context.Context, call model.ToolCall) model.ToolResult {
			order = append(order, "observe")
			return next(ctx, call)
		}
	}
	deny := func(model.ToolHandler) model.ToolHandler {
		return func(ctx context.Context, call model.ToolCall) model.ToolResult {
			order = append(order, "deny")
			return refused(call.ID, model.RefusedApproval, "read only")
		}
	}
	fakeGen = func(ctx context.Context, opts model.Options, req *model.Request) (*model.Response, error) {
		if len(req.Tools) != 1 || req.Tools[0].OriginalName != "files.Service.Write" {
			t.Errorf("unexpected delegated tools: %v", req.Tools)
			return &model.Response{Reply: "unexpected tools"}, nil
		}
		result := opts.ToolHandler(ctx, model.ToolCall{ID: "write", Name: req.Tools[0].Name})
		if result.Refused != model.RefusedApproval {
			t.Errorf("expected wrapper refusal, got %+v", result)
		}
		return &model.Response{Reply: "done"}, nil
	}
	defer func() { fakeGen = nil }()
	a := newTestAgent(Name("parent"), WithRegistry(reg), Services("files"), WrapTool(observe, deny))
	res := a.handleDelegate(context.Background(), model.ToolCall{ID: "delegate", Input: map[string]any{"task": "update file"}})
	if got := strings.Join(order, ","); got != "observe,deny" {
		t.Fatalf("wrapper order = %q, result: %+v", got, res)
	}
}

func TestLocalDelegatePolicy(t *testing.T) {
	reg := registry.NewMemoryRegistry()
	if err := reg.Register(&registry.Service{
		Name: "files", Version: "1", Nodes: []*registry.Node{{Id: "files", Address: "127.0.0.1:1"}},
		Endpoints: []*registry.Endpoint{{Name: "Service.Read"}, {Name: "Service.Write"}},
	}); err != nil {
		t.Fatal(err)
	}
	calls := 0
	cl := &fakeClient{Client: client.DefaultClient, callFn: func(ctx context.Context, req client.Request, rsp interface{}) error {
		calls++
		if req.Service() != "files" || req.Endpoint() != "Service.Read" {
			t.Errorf("unexpected RPC %s %s", req.Service(), req.Endpoint())
		}
		rsp.(*codecBytes.Frame).Data = []byte(`{"ok":true}`)
		return nil
	}}
	a := newTestAgent(Name("parent"), WithClient(cl), WithRegistry(reg), Services("files"),
		MaxSpend(10), ToolSpend("files_Service_Read", 6),
		ApproveTool(func(name string, _ map[string]any) (bool, string) { return name != "files_Service_Write", "read only" }),
		WithApproval(func(ctx context.Context, call model.ToolCall) (ApprovalDecision, error) {
			if call.Input["blocked"] == true {
				return ApprovalDecision{Status: ApprovalDenied}, nil
			}
			return ApprovalDecision{Status: ApprovalApproved}, nil
		}))
	defer func() { fakeGen = nil }()
	for i, tc := range []struct {
		name    string
		blocked bool
		want    string
	}{
		{"other.Service.Read", false, model.RefusedApproval},
		{"files_Service_Write", false, model.RefusedApproval},
		{"files_Service_Read", true, model.RefusedApproval},
		{"files_Service_Read", false, ""},
		{"files.Service.Read", false, model.RefusedSpendBudget},
	} {
		seen := false
		fakeGen = func(ctx context.Context, opts model.Options, req *model.Request) (*model.Response, error) {
			seen = true
			got := opts.ToolHandler(ctx, model.ToolCall{ID: "one", Name: tc.name, Input: map[string]any{"blocked": tc.blocked}})
			if got.Refused != tc.want {
				t.Errorf("%s: got %q, want %q", tc.name, got.Refused, tc.want)
			}
			return &model.Response{Reply: "done"}, nil
		}
		a.handleDelegate(context.Background(), model.ToolCall{ID: "delegate", Input: map[string]any{"task": fmt.Sprint("step ", i)}})
		if !seen {
			t.Fatal("delegate did not execute")
		}
	}
	if calls != 1 {
		t.Fatalf("got %d service calls, want 1", calls)
	}
}

func TestConcurrentDelegateSpend(t *testing.T) {
	a := newTestAgent(MaxSpend(10), ToolSpend("read", 6))
	started := make(chan struct{})
	release := make(chan struct{})
	done := make(chan model.ToolResult, 1)
	handle := a.spendWrap(func(_ context.Context, call model.ToolCall) model.ToolResult {
		if call.ID == "first" {
			close(started)
			<-release
			return refused(call.ID, model.RefusedApproval, "denied")
		}
		return model.ToolResult{}
	})
	call := func(id string) model.ToolResult {
		return handle(context.Background(), model.ToolCall{ID: id, Name: "read"})
	}
	go func() { done <- call("first") }()
	select {
	case <-started:
	case res := <-done:
		t.Fatalf("first tool never started: %q", res.Refused)
	}
	second := call("second")
	close(release)
	<-done
	if second.Refused != model.RefusedSpendBudget {
		t.Fatalf("second call should see outstanding reservation, got %q", second.Refused)
	}
	if got := call("third"); got.Refused != "" || a.spend.Load() != 6 {
		t.Fatalf("denied call did not release reservation: %q, spent %d", got.Refused, a.spend.Load())
	}
}
