package reader

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestReplaceEnvVars(t *testing.T) {
	os.Setenv("myBar", "cat")
	os.Setenv("MYBAR", "cat")
	os.Setenv("my_Bar", "cat")
	os.Setenv("myBar_", "cat")

	testData := []struct {
		expected string
		data     []byte
	}{
		// Right use cases
		{
			`{"foo": "bar", "baz": {"bar": "cat"}}`,
			[]byte(`{"foo": "bar", "baz": {"bar": "${myBar}"}}`),
		},
		{
			`{"foo": "bar", "baz": {"bar": "cat"}}`,
			[]byte(`{"foo": "bar", "baz": {"bar": "${MYBAR}"}}`),
		},
		{
			`{"foo": "bar", "baz": {"bar": "cat"}}`,
			[]byte(`{"foo": "bar", "baz": {"bar": "${my_Bar}"}}`),
		},
		{
			`{"foo": "bar", "baz": {"bar": "cat"}}`,
			[]byte(`{"foo": "bar", "baz": {"bar": "${myBar_}"}}`),
		},
		// Wrong use cases
		{
			`{"foo": "bar", "baz": {"bar": "${myBar-}"}}`,
			[]byte(`{"foo": "bar", "baz": {"bar": "${myBar-}"}}`),
		},
		{
			`{"foo": "bar", "baz": {"bar": "${}"}}`,
			[]byte(`{"foo": "bar", "baz": {"bar": "${}"}}`),
		},
		{
			`{"foo": "bar", "baz": {"bar": "$sss}"}}`,
			[]byte(`{"foo": "bar", "baz": {"bar": "$sss}"}}`),
		},
		{
			`{"foo": "bar", "baz": {"bar": "${sss"}}`,
			[]byte(`{"foo": "bar", "baz": {"bar": "${sss"}}`),
		},
		{
			`{"foo": "bar", "baz": {"bar": "{something}"}}`,
			[]byte(`{"foo": "bar", "baz": {"bar": "{something}"}}`),
		},
		// Use cases without replace env vars
		{
			`{"foo": "bar", "baz": {"bar": "cat"}}`,
			[]byte(`{"foo": "bar", "baz": {"bar": "cat"}}`),
		},
	}

	for _, test := range testData {
		res, err := ReplaceEnvVars(test.data)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Compare(test.expected, string(res)) != 0 {
			t.Fatalf("Expected %s got %s", test.expected, res)
		}
	}
}

func TestReplaceEnvVarsInJSONString(t *testing.T) {
	for _, test := range []struct{ value, want string }{
		{`pa"ss`, `pa"ss`},
		{`C:\Users\app`, `C:\Users\app`},
		{`C:\data\`, `C:\data\`},
		{"line 1\nline 2", "line 1\nline 2"},
		{"a & <b>", "a & <b>"},
		// valid in a JSON string already: kept as is, so it still unescapes
		{`C:\\temp`, `C:\temp`},
		{`line 1\nline 2`, "line 1\nline 2"},
	} {
		t.Setenv("B_VALUE", test.value)

		res, err := ReplaceEnvVars([]byte(`{"a\"b": "x ${B_VALUE} y"}`))
		if err != nil {
			t.Fatal(err)
		}

		var got map[string]string
		if err := json.Unmarshal(res, &got); err != nil {
			t.Fatalf("value %q: invalid JSON %s: %v", test.value, res, err)
		}
		if want := "x " + test.want + " y"; got[`a"b`] != want {
			t.Fatalf("Expected %q got %q", want, got[`a"b`])
		}
	}
}

func TestReplaceEnvVarsOutsideString(t *testing.T) {
	t.Setenv("B_VALUE", `{"a":1}`)

	res, err := ReplaceEnvVars([]byte(`{"v": ${B_VALUE}}`))
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"v": {"a":1}}`; string(res) != want {
		t.Fatalf("Expected %s got %s", want, res)
	}
}
