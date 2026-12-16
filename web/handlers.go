// Package web adapts service calls and agent turns to explicit HTTP routes.
package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go-micro.dev/v6/agent"
	"go-micro.dev/v6/client"
	microerrors "go-micro.dev/v6/errors"
)

// Call exposes one typed service operation. Mount it on an explicit HTTP route.
// Request context, including server-established metadata, reaches the RPC client.
func Call[Request, Response any](c client.Client, name, method string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req Request
		var rsp Response
		if r.Method != http.MethodGet && !decode(w, r, &req) {
			return
		}
		err := c.Call(r.Context(), c.NewRequest(name, method, &req, client.WithContentType("application/json")), &rsp)
		if err != nil {
			code := int(microerrors.FromError(err).Code)
			if code < 400 || code > 599 {
				code = 502
			}
			http.Error(w, err.Error(), code)
			return
		}
		reply(w, &rsp)
	})
}

// Chat exposes an agent client through JSON or SSE. Authentication middleware
// selects the session; the registered host authorizes it.
func Chat(g agent.Client) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Message string `json:"message"`
		}
		if !decode(w, r, &req) {
			return
		}
		if strings.TrimSpace(req.Message) == "" || len(req.Message) > 4000 {
			http.Error(w, "Message must be 1–4000 bytes", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		if !strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
			rsp, err := g.Ask(ctx, req.Message)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			reply(w, rsp)
			return
		}
		stream, err := g.StreamAsk(ctx, req.Message)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer func() { _ = stream.Close() }()
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Accel-Buffering", "no")
		control := http.NewResponseController(w)
		send := func(event string, v any) error {
			data, err := json.Marshal(v)
			if err != nil {
				return err
			}
			if _, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data); err != nil {
				return err
			}
			return control.Flush()
		}
		for {
			event, err := stream.Recv()
			if err == io.EOF {
				return
			}
			if err != nil {
				_ = send("error", map[string]string{"error": err.Error()})
				return
			}
			if err = send(string(event.Type), event); err != nil {
				return
			}
		}
	})
}
func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return false
	}
	if err := d.Decode(new(any)); err != io.EOF {
		http.Error(w, "Expected one JSON value", http.StatusBadRequest)
		return false
	}
	return true
}
