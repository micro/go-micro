package toolmeta

import (
	"reflect"
	"testing"
)

func TestFieldSchema(t *testing.T) {
	jsonType := func(goType string) string {
		switch goType {
		case "string":
			return "string"
		case "int64":
			return "integer"
		default:
			return "object"
		}
	}
	array := func(items string) map[string]any {
		return map[string]any{"type": "array", "items": map[string]any{"type": items}}
	}
	scalar := func(typ string) map[string]any {
		return map[string]any{"type": typ}
	}

	for goType, want := range map[string]map[string]any{
		"string":   scalar("string"),
		"int64":    scalar("integer"),
		"Item":     scalar("object"),
		"[]string": array("string"),
		"[]int64":  array("integer"),
		"[]Item":   array("object"),
		"[]uint8":  scalar("object"), // []byte or json.RawMessage
		"[]":       scalar("object"), // unnamed element type
	} {
		if got := FieldSchema(goType, jsonType); !reflect.DeepEqual(got, want) {
			t.Errorf("FieldSchema(%q) = %v, want %v", goType, got, want)
		}
	}
}
