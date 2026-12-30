package reader

import (
	"encoding/json"
	"os"
	"regexp"
)

var (
	envVar = regexp.MustCompile(`\$\{([A-Za-z0-9_]+)\}`)
	// envVarOrString matches a whole JSON string or a placeholder outside one
	envVarOrString = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|\$\{[A-Za-z0-9_]+\}`)
)

// ReplaceEnvVars replaces ${VAR} placeholders with environment variables.
// Inside a JSON string, a value that would make the string invalid, such as
// one with a quote or a newline, is escaped. Other values are inserted as is.
func ReplaceEnvVars(raw []byte) ([]byte, error) {
	if !envVar.Match(raw) {
		return raw, nil
	}
	res := envVarOrString.ReplaceAllStringFunc(string(raw), func(match string) string {
		if match[0] != '"' {
			return replaceEnvVars(match)
		}
		return envVar.ReplaceAllStringFunc(match, replaceInString)
	})
	return []byte(res), nil
}

// replaceInString returns the value of a placeholder found in a JSON string.
// A value that is already valid there is kept, as it may be escaped by hand.
func replaceInString(element string) string {
	v := replaceEnvVars(element)
	if json.Valid([]byte(`"` + v + `"`)) {
		return v
	}
	// marshaling a string can't fail
	b, _ := json.Marshal(v)
	return string(b[1 : len(b)-1])
}

func replaceEnvVars(element string) string {
	v := element[2 : len(element)-1]
	el := os.Getenv(v)
	return el
}
