package main

import (
	"context"
	"crypto/subtle"
	"net/http"

	"go-micro.dev/v6/agent"
	"go-micro.dev/v6/errors"
	"go-micro.dev/v6/metadata"
	"go-micro.dev/v6/server"
)

// This experiment has two local accounts. Identity is established here, never
// taken from a request body, user header, or model-produced tool arguments.
func authenticate(passwords map[string]string, access string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, ok := r.BasicAuth()
		expected, exists := passwords[user]
		if !ok || !exists || expected == "" || subtle.ConstantTimeCompare([]byte(password), []byte(expected)) != 1 {
			w.Header().Set("WWW-Authenticate", `Basic realm="Tasks", charset="UTF-8"`)
			http.Error(w, "Sign in required", http.StatusUnauthorized)
			return
		}
		ctx := metadata.Set(r.Context(), "tasks-user", user)
		ctx = metadata.Set(ctx, "tasks-access", access)
		ctx = agent.WithSession(ctx, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Agent sessions are selected from authenticated identity at the RPC boundary.
// A caller cannot choose another user's history by supplying a session ID.
func authorizeRPC(access string) server.HandlerWrapper {
	return func(next server.HandlerFunc) server.HandlerFunc {
		return func(ctx context.Context, req server.Request, rsp any) error {
			user, _ := metadata.Get(ctx, "tasks-user")
			key, _ := metadata.Get(ctx, "tasks-access")
			if (user != "alice" && user != "bob") || subtle.ConstantTimeCompare([]byte(key), []byte(access)) != 1 {
				return errors.Unauthorized("tasks", "Sign in required")
			}
			return next(agent.WithSession(ctx, user), req, rsp)
		}
	}
}
