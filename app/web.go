package app

import (
	"encoding/json"
	"net/http"

	"go-micro.dev/v6/agent"
	"go-micro.dev/v6/service"
	"go-micro.dev/v6/web"
)

// handler exposes only components owned by this app, not the entire registry.
func (a *application) handler() http.Handler {
	services := make(map[string]service.Service)
	for _, s := range a.opts.Services {
		services[s.Name()] = s
	}
	agents := make(map[string]http.Handler)
	for i, g := range a.opts.Agents {
		host := a.services[len(a.opts.Services)+i]
		agents[g.Name()] = web.Chat(agent.NewClient(g.Name(), host.Client()))
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/services/{service}/{method}", func(w http.ResponseWriter, r *http.Request) {
		s, ok := services[r.PathValue("service")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		web.Call[json.RawMessage, json.RawMessage](s.Client(), s.Name(), r.PathValue("method")).ServeHTTP(w, r)
	})
	mux.HandleFunc("POST /api/agents/{agent}", func(w http.ResponseWriter, r *http.Request) {
		h, ok := agents[r.PathValue("agent")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		h.ServeHTTP(w, r)
	})
	mux.Handle("/", http.FileServer(http.Dir("ui")))
	return mux
}
