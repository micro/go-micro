// Package toolmeta defines endpoint metadata shared by service registration
// and tool discovery.
package toolmeta

import "strings"

// RequestDescriptionPrefix prefixes top-level request field names as exposed
// by the registry. Keeping descriptions in endpoint metadata preserves the
// existing registry wire format and public struct layouts.
const RequestDescriptionPrefix = "request.description."

// FieldDescription returns the registered description or the caller's
// existing default when no nonempty description was registered.
func FieldDescription(metadata map[string]string, name, fallback string) string {
	if description := metadata[RequestDescriptionPrefix+name]; description != "" {
		return description
	}
	return fallback
}

// FieldSchema returns the JSON schema for a registered Go type name. Slices
// become arrays; jsonType maps every other name, including slice elements.
//
// "[]uint8" is left to jsonType because the registry records both []byte (a
// base64 string in JSON) and json.RawMessage (any JSON) that way. So is "[]",
// a slice whose element type has no name.
func FieldSchema(goType string, jsonType func(string) string) map[string]any {
	elem, ok := strings.CutPrefix(goType, "[]")
	if ok && elem != "" && elem != "uint8" {
		return map[string]any{"type": "array", "items": map[string]any{"type": jsonType(elem)}}
	}
	return map[string]any{"type": jsonType(goType)}
}
