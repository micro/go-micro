package eval

import (
	"context"
	"errors"
	"go-micro.dev/v6/model"
)

// The offline provider sees only the real request. It never reads assertions.
type fixture struct{ opts model.Options }

func (f *fixture) Init(opts ...model.Option) error { f.opts = model.NewOptions(opts...); return nil }
func (f *fixture) Options() model.Options          { return f.opts }
func (f *fixture) String() string                  { return "eval-fixture" }
func (f *fixture) Stream(context.Context, *model.Request, ...model.GenerateOption) (model.Stream, error) {
	return nil, errors.New("eval: fixture does not stream")
}
func (f *fixture) Generate(ctx context.Context, req *model.Request, _ ...model.GenerateOption) (*model.Response, error) {
	for _, t := range req.Tools {
		if t.Name == "lookup" {
			call := model.ToolCall{ID: "fixture", Name: t.Name, Input: map[string]any{}}
			res := f.opts.ToolHandler(ctx, call)
			if res.Refused != "" {
				return nil, errors.New("eval: lookup refused")
			}
			call.Result = res.Content
			return &model.Response{Reply: res.Content, ToolCalls: []model.ToolCall{call}}, nil
		}
	}
	return &model.Response{Reply: req.Prompt}, nil
}

func init() {
	model.Register("eval-fixture", func(options ...model.Option) model.Model { return &fixture{model.NewOptions(options...)} })
}
