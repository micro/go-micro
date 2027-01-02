package agent

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"go-micro.dev/v6/model"
)

func TestParseTextToolCallsMiniMaxTaggedMarkup(t *testing.T) {
	tools := []model.Tool{{Name: "task_TaskService_Add"}}
	reply := `<tool_calls>
<tool_call>{"name":"task_TaskService_Add","arguments":{"title":"Design"}}</tool_call>
<tool_call>{"name":"task_TaskService_Add","arguments":{"title":"Build"}}</tool_call>
<tool_call>{"name":"task_TaskService_Add","arguments":{"title":"Ship"}}</tool_call>
</tool_calls>`

	calls := parseTextToolCalls(reply, tools)
	if len(calls) != 3 {
		t.Fatalf("parseTextToolCalls returned %d calls, want 3: %+v", len(calls), calls)
	}
	for i, want := range []string{"Design", "Build", "Ship"} {
		if calls[i].Name != "task_TaskService_Add" {
			t.Fatalf("call %d name = %q, want task_TaskService_Add", i, calls[i].Name)
		}
		if got := calls[i].Input["title"]; got != want {
			t.Fatalf("call %d title = %v, want %q", i, got, want)
		}
	}
}

func TestParseTextToolCallsFunctionTaggedMarkup(t *testing.T) {
	tools := []model.Tool{{Name: "task_TaskService_Add"}}
	reply := `<function=task_TaskService_Add>{"title":"Design"}</function>`

	calls := parseTextToolCalls(reply, tools)
	if len(calls) != 1 {
		t.Fatalf("parseTextToolCalls returned %d calls, want 1: %+v", len(calls), calls)
	}
	if got := calls[0].Input["title"]; got != "Design" {
		t.Fatalf("title = %v, want Design", got)
	}
}

func TestParseTextToolCallsCreateAliasForAddTool(t *testing.T) {
	tools := []model.Tool{{Name: "task_TaskService_Add", OriginalName: "task.TaskService.Add"}}
	reply := `<tool_call>{"name":"task_TaskService_Create","arguments":{"title":"Design"}}</tool_call>`

	calls := parseTextToolCalls(reply, tools)
	if len(calls) != 1 {
		t.Fatalf("parseTextToolCalls returned %d calls, want 1: %+v", len(calls), calls)
	}
	if calls[0].Name != "task_TaskService_Add" {
		t.Fatalf("call name = %q, want canonical task_TaskService_Add", calls[0].Name)
	}
	if got := calls[0].Input["title"]; got != "Design" {
		t.Fatalf("title = %v, want Design", got)
	}
}

func TestParseTextToolCallsOpenAICompatibleFunctionArgumentsString(t *testing.T) {
	tools := []model.Tool{{Name: "delegate"}}
	reply := `<tool_call>{"id":"call-2","type":"function","function":{"name":"delegate","arguments":"{\"task\":\"summarize the conformance marker\",\"to\":\"blocked-reviewer\"}"}}</tool_call>`

	calls := parseTextToolCalls(reply, tools)
	if len(calls) != 1 {
		t.Fatalf("parseTextToolCalls returned %d calls, want 1: %+v", len(calls), calls)
	}
	if calls[0].Name != "delegate" {
		t.Fatalf("call name = %q, want delegate", calls[0].Name)
	}
	if got := calls[0].Input["task"]; got != "summarize the conformance marker" {
		t.Fatalf("task = %v, want summarize the conformance marker", got)
	}
	if got := calls[0].Input["to"]; got != "blocked-reviewer" {
		t.Fatalf("to = %v, want blocked-reviewer", got)
	}
}

func TestParseTextToolCallsTaggedMarkupWithSpacedNameAttribute(t *testing.T) {
	tools := []model.Tool{{Name: "delegate"}}
	reply := `<tool_call name = "delegate">{"task":"summarize the conformance marker","to":"blocked-reviewer"}</tool_call>`

	calls := parseTextToolCalls(reply, tools)
	if len(calls) != 1 {
		t.Fatalf("parseTextToolCalls returned %d calls, want 1: %+v", len(calls), calls)
	}
	if calls[0].Name != "delegate" {
		t.Fatalf("call name = %q, want delegate", calls[0].Name)
	}
	if got := calls[0].Input["to"]; got != "blocked-reviewer" {
		t.Fatalf("to = %v, want blocked-reviewer", got)
	}
}

func TestParseTextToolCallsHTMLEscapedTaggedMarkup(t *testing.T) {
	tools := []model.Tool{{Name: "delegate"}}
	reply := `&lt;tool_call name=&quot;delegate&quot;&gt;{"task":"summarize the conformance marker","to":"blocked-reviewer"}&lt;/tool_call&gt;`

	calls := parseTextToolCalls(reply, tools)
	if len(calls) != 1 {
		t.Fatalf("parseTextToolCalls returned %d calls, want 1: %+v", len(calls), calls)
	}
	if calls[0].Name != "delegate" {
		t.Fatalf("call name = %q, want delegate", calls[0].Name)
	}
	if got := calls[0].Input["task"]; got != "summarize the conformance marker" {
		t.Fatalf("task = %v, want summarize the conformance marker", got)
	}
}

func TestParseTextToolCallsKeepsHTMLEntitiesInArguments(t *testing.T) {
	tools := []model.Tool{{Name: "workspace_write"}}
	for _, tc := range []struct {
		name  string
		reply string
		want  string
	}{
		{
			name:  "plain JSON with quote entities",
			reply: `{"name":"workspace_write","arguments":{"content":"<a title=&quot;x&quot;>"}}`,
			want:  `<a title=&quot;x&quot;>`,
		},
		{
			name:  "fenced JSON with ampersand entity",
			reply: "```json\n" + `{"name":"workspace_write","arguments":{"content":"<p>Tom &amp; Jerry</p>"}}` + "\n```",
			want:  `<p>Tom &amp; Jerry</p>`,
		},
		{
			name:  "tool_call tag with angle bracket entities",
			reply: `<tool_call>{"name":"workspace_write","arguments":{"content":"<code>&lt;br&gt; &amp;amp;</code>"}}</tool_call>`,
			want:  `<code>&lt;br&gt; &amp;amp;</code>`,
		},
		{
			name:  "function call syntax with entity-like query parameter",
			reply: `workspace_write({"content":"/?a=1&copy=2"})`,
			want:  `/?a=1&copy=2`,
		},
		{
			name:  "escaped tag around plain JSON",
			reply: `&lt;tool_call name=&quot;workspace_write&quot;&gt;{"content":"a &quot;b&quot;"}&lt;/tool_call&gt;`,
			want:  `a &quot;b&quot;`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := parseTextToolCalls(tc.reply, tools)
			if len(calls) != 1 {
				t.Fatalf("parseTextToolCalls returned %d calls, want 1: %+v", len(calls), calls)
			}
			if got := calls[0].Input["content"]; got != tc.want {
				t.Fatalf("content = %q, want %q", got, tc.want)
			}
		})
	}

	t.Run("fully escaped reply is still parsed", func(t *testing.T) {
		reply := `{&quot;name&quot;:&quot;workspace_write&quot;,&quot;arguments&quot;:{&quot;content&quot;:&quot;hello&quot;}}`

		calls := parseTextToolCalls(reply, tools)
		if len(calls) != 1 {
			t.Fatalf("parseTextToolCalls returned %d calls, want 1: %+v", len(calls), calls)
		}
		if got := calls[0].Input["content"]; got != "hello" {
			t.Fatalf("content = %q, want %q", got, "hello")
		}
	})
}

func TestParseTextToolCallsMixedEscapedAndPlainMarkup(t *testing.T) {
	tools := []model.Tool{{Name: "delegate"}, {Name: "echo"}}
	for _, tc := range []struct {
		name  string
		reply string
		want  []string
	}{
		{
			name:  "escaped tag after plain tag",
			reply: `<tool_call name="echo">{"v":"1"}</tool_call> &lt;tool_call name="delegate"&gt;{"task":"x"}&lt;/tool_call&gt;`,
			want:  []string{"echo", "delegate"},
		},
		{
			name:  "escaped JSON after plain JSON",
			reply: `<tool_call name="echo">{"v":"1"}</tool_call><tool_call name="delegate">{&quot;task&quot;:&quot;x&quot;}</tool_call>`,
			want:  []string{"echo", "delegate"},
		},
		{
			name:  "function syntax inside an argument",
			reply: `&lt;tool_call name="delegate"&gt;{"task":"run echo({}) now"}&lt;/tool_call&gt;`,
			want:  []string{"delegate"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			for _, call := range parseTextToolCalls(tc.reply, tools) {
				got = append(got, call.Name)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("calls = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestUnescapeOutsideJSONInsideBrokenObject(t *testing.T) {
	for _, tc := range []struct {
		name string
		text string
		want string
	}{
		{
			name: "closed object before the error",
			text: `{"a":{"v":"&amp;"} &amp; {"b":"&amp;"}`,
			want: `{"a":{"v":"&amp;"} & {"b":"&amp;"}`,
		},
		{
			name: "object at the error",
			text: `&lt;{ {"v":"&amp;"}`,
			want: `<{ {"v":"&amp;"}`,
		},
		{
			name: "object in an unescaped string",
			text: `{"a":"{"v":"&amp;"}"} &amp;`,
			want: `{"a":"{"v":"&amp;"}"} &`,
		},
		{
			name: "braces and escaped quotes in a string",
			text: `{"a":"}\"{","b":{"v":"&amp;"},&amp;}`,
			want: `{"a":"}\"{","b":{"v":"&amp;"},&}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := unescapeOutsideJSON(tc.text); got != tc.want {
				t.Fatalf("unescapeOutsideJSON = %q, want %q", got, tc.want)
			}
		})
	}
}

// brokenNestedJSON returns nested objects with a syntax error at the deepest level.
func brokenNestedJSON(levels int) string {
	return strings.Repeat(`{"a":`, levels) + "&amp;"
}

func TestUnescapeOutsideJSONDecodesBrokenNestingOnce(t *testing.T) {
	const levels = 1000
	text := brokenNestedJSON(levels)
	// A single decode allocates about once per level at most, a decode at
	// every level several times that.
	allocs := testing.AllocsPerRun(1, func() { unescapeOutsideJSON(text) })
	if allocs > 2*levels {
		t.Fatalf("unescapeOutsideJSON made %.0f allocations for %d levels", allocs, levels)
	}
}

func BenchmarkUnescapeOutsideJSONBrokenNesting(b *testing.B) {
	for _, levels := range []int{100, 1000, 5000, 20000} {
		text := brokenNestedJSON(levels)
		b.Run(fmt.Sprintf("levels=%d", levels), func(b *testing.B) {
			b.SetBytes(int64(len(text)))
			b.ReportAllocs()
			for b.Loop() {
				unescapeOutsideJSON(text)
			}
		})
	}
}

func TestParseTextToolCallsFunctionCallSyntax(t *testing.T) {
	tools := []model.Tool{{Name: "delegate"}}
	reply := `I will now call delegate({"task":"summarize the conformance marker","to":"blocked-reviewer"}) before answering.`

	calls := parseTextToolCalls(reply, tools)
	if len(calls) != 1 {
		t.Fatalf("parseTextToolCalls returned %d calls, want 1: %+v", len(calls), calls)
	}
	if calls[0].Name != "delegate" {
		t.Fatalf("call name = %q, want delegate", calls[0].Name)
	}
	if got := calls[0].Input["task"]; got != "summarize the conformance marker" {
		t.Fatalf("task = %v, want summarize the conformance marker", got)
	}
	if got := calls[0].Input["to"]; got != "blocked-reviewer" {
		t.Fatalf("to = %v, want blocked-reviewer", got)
	}
}

func TestParseTextToolCallsFunctionCallSyntaxHandlesNestedJSON(t *testing.T) {
	tools := []model.Tool{{Name: "delegate"}}
	reply := `delegate({
		"task":"summarize the {escaped} marker",
		"meta":{"note":"paren ) and brace } in string"},
		"to":"blocked-reviewer"
	})`

	calls := parseTextToolCalls(reply, tools)
	if len(calls) != 1 {
		t.Fatalf("parseTextToolCalls returned %d calls, want 1: %+v", len(calls), calls)
	}
	if got := calls[0].Input["task"]; got != "summarize the {escaped} marker" {
		t.Fatalf("task = %v, want nested JSON-safe task", got)
	}
	if got := calls[0].Input["to"]; got != "blocked-reviewer" {
		t.Fatalf("to = %v, want blocked-reviewer", got)
	}
}
