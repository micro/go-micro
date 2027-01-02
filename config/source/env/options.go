package env

import (
	"context"
	"strings"

	"go-micro.dev/v6/config/source"
)

type strippedPrefixKey struct{}
type prefixKey struct{}
type asStringKey struct{}

// WithStrippedPrefix sets the environment variable prefixes to scope to.
// These prefixes will be removed from the actual config entries.
func WithStrippedPrefix(p ...string) source.Option {
	return func(o *source.Options) {
		if o.Context == nil {
			o.Context = context.Background()
		}

		o.Context = context.WithValue(o.Context, strippedPrefixKey{}, appendUnderscore(p))
	}
}

// WithPrefix sets the environment variable prefixes to scope to.
// These prefixes will not be removed. Each prefix will be considered a top level config entry.
func WithPrefix(p ...string) source.Option {
	return func(o *source.Options) {
		if o.Context == nil {
			o.Context = context.Background()
		}
		o.Context = context.WithValue(o.Context, prefixKey{}, appendUnderscore(p))
	}
}

// AsString disables automatic number and boolean conversion so all environment
// variable values are stored as strings.
//
// By default, values that parse as integers or booleans are stored as those
// types so typed Scan into int or bool fields works. With AsString, values
// preserve their exact text (such as leading zeros or large numeric IDs) and
// remain readable via String, StringSlice, StringMap, Int, Float64, and Bool,
// but Scan into non-string fields (such as int or bool) will fail because
// values are encoded as JSON strings.
func AsString() source.Option {
	return func(o *source.Options) {
		if o.Context == nil {
			o.Context = context.Background()
		}
		o.Context = context.WithValue(o.Context, asStringKey{}, true)
	}
}

func appendUnderscore(prefixes []string) []string {
	//nolint:prealloc
	var result []string
	for _, p := range prefixes {
		if !strings.HasSuffix(p, "_") {
			result = append(result, p+"_")
			continue
		}

		result = append(result, p)
	}

	return result
}
