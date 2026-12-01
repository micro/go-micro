package cloudflare

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"go-micro.dev/v6/model"
)

func TestDecide(t *testing.T) {
	for _, selector := range []string{"", "clairic", "@cf/cloudflare/clairic"} {
		t.Run(selector, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/client/v4/accounts/account/ai/run/@cf/cloudflare/clairic" {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				if r.Header.Get("Authorization") != "Bearer token" || r.Header.Get("Content-Type") != "application/json" {
					t.Error("missing credentials or content type")
				}
				var body map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				wantModel := selector
				if wantModel == "" {
					wantModel = "@cf/cloudflare/clairic"
				}
				if string(body["model"]) != fmt.Sprintf("%q", wantModel) || string(body["state"]) != `"Invoice is overdue"` || body["questions"] != nil {
					t.Errorf("unexpected body: %s", body)
				}
				var fields map[string]map[string]any
				if err := json.Unmarshal(body["fields"], &fields); err != nil {
					t.Error(err)
				}
				if fields["urgent"]["type"] != "boolean" || fields["urgent"]["instructions"] != "Is this urgent?" || len(fields) != 5 {
					t.Errorf("unexpected fields: %#v", fields)
				}
				fmt.Fprint(w, `{"success":true,"result":{"model":"clairic-27b","answers":{
   "urgent":{"type":"boolean","value":false,"confidence":0.9,"p_null":0,"valid":true,"complete":true},
   "name":{"type":"text","value":"Northwind","confidence":0.8},
   "total":{"type":"number","value":0,"confidence":1},
   "date":{"type":"date","value":"2026-12-01","confidence":0.95},
   "missing":{"type":"text","value":null,"confidence":0.99,"p_null":1}
  },"usage":{"input_tokens":12,"output_tokens":3}}}`)
			}))
			defer server.Close()
			p := model.NewDecider("cloudflare", model.WithAPIKey("token"), model.WithBaseURL(server.URL+"/client/v4/accounts/account/ai/"))
			result, err := p.Decide(context.Background(), &model.DecisionRequest{Model: selector, State: "Invoice is overdue", Questions: map[string]model.Question{
				"urgent": {Type: model.Boolean, Instructions: "Is this urgent?"},
				"name":   {Type: model.Text}, "total": {Type: model.Number}, "date": {Type: model.Date}, "missing": {Type: model.Text},
			}})
			if err != nil {
				t.Fatal(err)
			}
			if result.Model != "clairic-27b" || result.Usage.TotalTokens != 15 {
				t.Fatalf("unexpected response: %#v", result)
			}
			for name, want := range map[string]any{"urgent": false, "name": "Northwind", "total": float64(0), "date": "2026-12-01", "missing": nil} {
				if !reflect.DeepEqual(result.Answers[name].Value, want) {
					t.Errorf("%s = %#v, want %#v", name, result.Answers[name].Value, want)
				}
			}
			if result.Answers["missing"].Probabilities["null"] != 1 || result.Answers["urgent"].Confidence != 0.9 {
				t.Fatal("lost probabilities or confidence")
			}
		})
	}
}

func TestInvalidRequests(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("invalid request reached server") }))
	defer server.Close()
	p := NewProvider(model.WithBaseURL(server.URL), model.WithAPIKey("token"))
	cases := []*model.DecisionRequest{nil, {}, {State: "", Questions: map[string]model.Question{"q": {Type: model.Text}}}, {State: map[string]any{"a": 1}, Questions: map[string]model.Question{"q": {Type: model.Text}}}}
	for _, typ := range []model.QuestionType{model.Noul, model.Choice, model.Score, "estimate", "unknown"} {
		cases = append(cases, &model.DecisionRequest{State: "hello", Questions: map[string]model.Question{"q": {Type: typ}}})
	}
	cases = append(cases,
		&model.DecisionRequest{State: "hello", Model: "other", Questions: map[string]model.Question{"q": {Type: model.Text}}},
		&model.DecisionRequest{State: "hello", Questions: map[string]model.Question{"q": {Type: model.Text, Instructions: []string{"x"}}}},
		&model.DecisionRequest{State: "hello", Questions: map[string]model.Question{"q": {Type: model.Text, Criteria: map[string]string{"a": "b"}}}},
	)
	for i, req := range cases {
		if _, err := p.Decide(context.Background(), req); err == nil {
			t.Errorf("case %d accepted", i)
		}
	}
	req := &model.DecisionRequest{State: "hello", Questions: map[string]model.Question{"q": {Type: model.Text}}}
	for _, p := range []*Provider{NewProvider(), NewProvider(model.WithAPIKey("token")), NewProvider(model.WithBaseURL(server.URL))} {
		if _, err := p.Decide(context.Background(), req); err == nil {
			t.Error("accepted missing configuration")
		}
	}
}

func TestInvalidAnswers(t *testing.T) {
	for _, answer := range []string{
		`{}`, `{"type":"boolean","value":true,"confidence":1}`, `{"type":"text","confidence":1}`,
		`{"type":"text","value":42,"confidence":1}`, `{"type":"text","value":"ok"}`, `{"type":"text","value":"ok","confidence":2}`,
		`{"type":"text","value":null,"confidence":0.9,"valid":false}`, `{"type":"text","value":"ok","confidence":0.9,"complete":false}`,
		`{"type":"text","value":null,"confidence":0.9,"p_null":-1}`,
	} {
		t.Run(answer, func(t *testing.T) {
			_, err := decodeResponse([]byte(`{"answers":{"q":`+answer+`}}`), map[string]model.Question{"q": {Type: model.Text}})
			if err == nil {
				t.Fatal("accepted invalid answer")
			}
		})
	}
	for _, body := range []string{`null`, `{}`, `{"answers":{"other":{"type":"text","value":"ok","confidence":1}}}`, `{"truncated":true}`, `not json`} {
		if _, err := decodeResponse([]byte(body), map[string]model.Question{"q": {Type: model.Text}}); err == nil {
			t.Errorf("accepted %s", body)
		}
	}
	if _, err := decodeResponse([]byte(`{"answers":{"q":{"type":"date","value":"yesterday","confidence":1}}}`), map[string]model.Question{"q": {Type: model.Date}}); err == nil {
		t.Error("accepted invalid date")
	}
}

func TestAPIErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"rate limit", 429, `{"errors":[{"message":"rate limited"}]}`},
		{"unsuccessful", 200, `{"success":false,"errors":[{"message":"failed"}]}`},
		{"missing result", 200, `{"success":true}`},
		{"invalid JSON", 200, `broken`},
		{"oversized", 200, strings.Repeat(" ", (16<<20)+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status); fmt.Fprint(w, tc.body) }))
			defer s.Close()
			p := NewProvider(model.WithAPIKey("token"), model.WithBaseURL(s.URL))
			_, err := p.Decide(context.Background(), &model.DecisionRequest{State: "hello", Questions: map[string]model.Question{"q": {Type: model.Text}}})
			if err == nil {
				t.Fatal("accepted bad response")
			}
			if tc.status == 429 {
				var e *model.HTTPError
				if !errors.As(err, &e) {
					t.Fatalf("lost HTTP error: %v", err)
				}
			}
		})
	}
}

func TestCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p := NewProvider(model.WithAPIKey("token"), model.WithBaseURL("http://127.0.0.1:1"))
	_, err := p.Decide(ctx, &model.DecisionRequest{State: "hello", Questions: map[string]model.Question{"q": {Type: model.Text}}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}
