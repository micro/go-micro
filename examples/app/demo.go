package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"go-micro.dev/v6/model"
)

// The demo is a deterministic model substitute, not an LLM. It still uses
// the real agent, discovered tool schemas, tool handler, and service RPC.
type demoModel struct{ opts model.Options }

func init() {
	model.Register("tasks-demo", func(opts ...model.Option) model.Model {
		return &demoModel{opts: model.NewOptions(opts...)}
	})
}
func (m *demoModel) Init(opts ...model.Option) error {
	for _, o := range opts {
		o(&m.opts)
	}
	return nil
}
func (m *demoModel) Options() model.Options { return m.opts }
func (m *demoModel) String() string         { return "tasks-demo" }
func (m *demoModel) Stream(context.Context, *model.Request, ...model.GenerateOption) (model.Stream, error) {
	return nil, model.ErrStreamingUnsupported
}
func (m *demoModel) Generate(ctx context.Context, req *model.Request, opts ...model.GenerateOption) (*model.Response, error) {
	prompt := strings.TrimSpace(req.Prompt)
	method := ""
	input := map[string]any{}
	switch {
	case strings.EqualFold(prompt, "conversation"):
		b, _ := json.Marshal(req.Messages)
		return &model.Response{Reply: string(b)}, nil
	case strings.EqualFold(prompt, "list tasks"):
		method = "List"
	case strings.HasPrefix(strings.ToLower(prompt), "add task "):
		method, input["title"] = "Create", strings.TrimSpace(prompt[len("add task "):])
	case strings.HasPrefix(strings.ToLower(prompt), "complete task "):
		id, err := strconv.Atoi(strings.TrimSpace(prompt[len("complete task "):]))
		if err != nil {
			return &model.Response{Reply: "Use complete task followed by a task number."}, nil
		}
		method, input["id"] = "Complete", id
	default:
		return &model.Response{Reply: "This is a scripted demo, not an AI model. Try: list tasks, add task Review the proposal, or complete task 1."}, nil
	}
	for _, tool := range req.Tools {
		if tool.OriginalName != "tasks.Tasks."+method {
			continue
		}
		call := model.ToolCall{ID: "demo", Name: tool.Name, Input: input}
		result := m.opts.ToolHandler(ctx, call)
		call.Result = result.Content
		return &model.Response{Reply: result.Content, ToolCalls: []model.ToolCall{call}}, nil
	}
	return nil, fmt.Errorf("task tool %s was not discovered", method)
}
