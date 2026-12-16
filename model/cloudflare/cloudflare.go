// Package cloudflare implements Clairic decisions through Workers AI.
// Chat models use the existing OpenAI provider with a Workers AI base URL.
package cloudflare

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go-micro.dev/v6/model"
)

func init() {
	model.RegisterDecider("cloudflare", func(opts ...model.Option) model.Decider {
		return NewProvider(opts...)
	})
}

// Provider evaluates typed questions using Clairic.
type Provider struct {
	opts model.Options
}

var _ model.Decider = (*Provider)(nil)

// NewProvider requires an API key and an account-specific base URL ending in /ai.
func NewProvider(opts ...model.Option) *Provider {
	options := model.NewOptions(opts...)
	if options.Model == "" {
		options.Model = "@cf/cloudflare/clairic"
	}
	return &Provider{opts: options}
}

func (p *Provider) Init(opts ...model.Option) error {
	for _, opt := range opts {
		opt(&p.opts)
	}
	return nil
}

func (p *Provider) Options() model.Options { return p.opts }
func (p *Provider) String() string         { return "cloudflare" }

// Decide evaluates text input. Unsupported question types are rejected rather
// than approximating Jev probabilities with Clairic confidence scores.
func (p *Provider) Decide(ctx context.Context, req *model.DecisionRequest) (*model.DecisionResponse, error) {
	if req == nil || len(req.Questions) == 0 {
		return nil, fmt.Errorf("cloudflare: questions are required")
	}
	if p.opts.APIKey == "" || p.opts.BaseURL == "" {
		return nil, fmt.Errorf("cloudflare: API key and account-specific base URL are required")
	}
	state, ok := req.State.(string)
	if !ok || strings.TrimSpace(state) == "" {
		return nil, fmt.Errorf("cloudflare: state must be non-empty text")
	}
	name := req.Model
	if name == "" {
		name = p.opts.Model
	}
	if name != "clairic" && name != "@cf/cloudflare/clairic" {
		return nil, fmt.Errorf("cloudflare: unsupported decision model %q", name)
	}
	type field struct {
		Type         model.QuestionType `json:"type"`
		Instructions string             `json:"instructions,omitempty"`
	}
	fields := make(map[string]field, len(req.Questions))
	for name, q := range req.Questions {
		switch q.Type {
		case model.Boolean, model.Text, model.Number, model.Date:
		default:
			return nil, fmt.Errorf("cloudflare: question %q has unsupported type %q", name, q.Type)
		}
		instructions, ok := q.Instructions.(string)
		if q.Instructions != nil && !ok {
			return nil, fmt.Errorf("cloudflare: question %q requires text instructions", name)
		}
		if q.Criteria != nil {
			return nil, fmt.Errorf("cloudflare: question %q does not support criteria", name)
		}
		fields[name] = field{q.Type, instructions}
	}
	body, err := json.Marshal(struct {
		Model  string           `json:"model"`
		State  string           `json:"state"`
		Fields map[string]field `json:"fields"`
	}{name, state, fields})
	if err != nil {
		return nil, fmt.Errorf("cloudflare: encode request: %w", err)
	}
	endpoint := strings.TrimRight(p.opts.BaseURL, "/") + "/run/@cf/cloudflare/clairic"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("cloudflare: create request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+p.opts.APIKey)
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("cloudflare: request failed: %w", err)
	}
	defer response.Body.Close()
	const maxResponse = 16 << 20
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponse+1))
	if err != nil {
		return nil, fmt.Errorf("cloudflare: read response: %w", err)
	}
	if len(data) > maxResponse {
		return nil, fmt.Errorf("cloudflare: response exceeds 16 MiB")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, model.NewHTTPError(response, data)
	}
	// Workers AI REST wraps model output in a result envelope.
	var envelope struct {
		Success bool            `json:"success"`
		Result  json.RawMessage `json:"result"`
		Errors  json.RawMessage `json:"errors"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, fmt.Errorf("cloudflare: decode response: %w", err)
	}
	if !envelope.Success {
		return nil, fmt.Errorf("cloudflare: unsuccessful response: %s", envelope.Errors)
	}
	return decodeResponse(envelope.Result, req.Questions)
}

func decodeResponse(data []byte, questions map[string]model.Question) (*model.DecisionResponse, error) {
	var result struct {
		Model   string `json:"model"`
		Answers map[string]struct {
			Type       model.QuestionType `json:"type"`
			Value      json.RawMessage    `json:"value"`
			Confidence *float64           `json:"confidence"`
			Null       *float64           `json:"p_null"`
			Valid      *bool              `json:"valid"`
			Complete   *bool              `json:"complete"`
		} `json:"answers"`
		Truncated bool        `json:"truncated"`
		Usage     model.Usage `json:"usage"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("cloudflare: decode result: %w", err)
	}
	if result.Truncated {
		return nil, fmt.Errorf("cloudflare: incomplete decision response")
	}
	if len(result.Answers) != len(questions) {
		return nil, fmt.Errorf("cloudflare: response does not answer every question")
	}
	out := &model.DecisionResponse{Model: result.Model, Answers: make(map[string]model.Answer), Usage: result.Usage}
	out.Usage.TotalTokens = out.Usage.InputTokens + out.Usage.OutputTokens
	for name, q := range questions {
		a, ok := result.Answers[name]
		if !ok || a.Type != q.Type || len(a.Value) == 0 {
			return nil, fmt.Errorf("cloudflare: missing or mismatched answer for %q", name)
		}
		if (a.Valid != nil && !*a.Valid) || (a.Complete != nil && !*a.Complete) {
			return nil, fmt.Errorf("cloudflare: invalid or incomplete answer for %q", name)
		}
		if a.Confidence == nil || *a.Confidence < 0 || *a.Confidence > 1 {
			return nil, fmt.Errorf("cloudflare: invalid confidence for %q", name)
		}
		answer := model.Answer{Type: q.Type, Confidence: *a.Confidence}
		if err := json.Unmarshal(a.Value, &answer.Value); err != nil {
			return nil, fmt.Errorf("cloudflare: decode value for %q: %w", name, err)
		}
		if answer.Value != nil {
			valid := false
			switch q.Type {
			case model.Boolean:
				_, valid = answer.Value.(bool)
			case model.Text:
				_, valid = answer.Value.(string)
			case model.Number:
				_, valid = answer.Value.(float64)
			case model.Date:
				if date, ok := answer.Value.(string); ok {
					_, err := time.Parse("2006-01-02", date)
					valid = err == nil
				}
			}
			if !valid {
				return nil, fmt.Errorf("cloudflare: invalid value for %q", name)
			}
		}
		if a.Null != nil {
			if *a.Null < 0 || *a.Null > 1 {
				return nil, fmt.Errorf("cloudflare: invalid null probability for %q", name)
			}
			answer.Probabilities = map[string]float64{"null": *a.Null}
		}
		out.Answers[name] = answer
	}
	return out, nil
}
