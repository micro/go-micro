// Package toolmeta defines endpoint metadata shared by service registration
// and tool discovery.
package toolmeta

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
