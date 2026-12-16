package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"

	"go-micro.dev/v6/agent"
	"go-micro.dev/v6/app"
	"go-micro.dev/v6/metadata"
	"go-micro.dev/v6/service"
	"go-micro.dev/v6/store"
	"go-micro.dev/v6/web"
)

//go:embed index.html
var page []byte

type config struct {
	Address, Provider, Model, APIKey, BaseURL string
	Demo                                      bool
	Passwords                                 map[string]string
}

func newApplication(c config) (app.App, error) {
	access := rand.Text()
	svc := service.New(service.Name("tasks"), service.Address("127.0.0.1:0"), service.Store(store.NewMemoryStore()))
	if err := svc.Handle(&Tasks{access: access}); err != nil {
		return nil, err
	}
	provider := c.Provider
	if c.Demo {
		provider = "tasks-demo"
	}
	organizer := agent.New(agent.Name("organizer"), agent.Services("tasks"),
		agent.WithStore(store.NewMemoryStore()),
		agent.Provider(provider), agent.Model(c.Model),
		agent.APIKey(c.APIKey), agent.BaseURL(c.BaseURL), agent.MaxSteps(6),
		agent.Prompt("Manage the user's tasks. Use Tasks.List to check current tasks and IDs. Use Tasks.Create to add a task and Tasks.Complete only when asked to finish one. Never claim success without a successful tool result."),
		agent.ApproveTool(func(name string, _ map[string]any) (bool, string) {
			switch name {
			case "tasks.Tasks.List", "tasks.Tasks.Create", "tasks.Tasks.Complete", "tasks_Tasks_List", "tasks_Tasks_Create", "tasks_Tasks_Complete":
				return true, ""
			}
			return false, "Only task operations are allowed in this app"
		}))

	application := app.New(app.Name("tasks"), app.Address(c.Address), app.Services(svc), app.Agents(organizer), app.WrapHandler(authorizeRPC(access)))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /api/config", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"demo": c.Demo, "user": func() string { u, _ := metadata.Get(r.Context(), "tasks-user"); return u }()})
	})
	mux.Handle("GET /api/tasks", web.Call[ListRequest, ListResponse](svc.Client(), "tasks", "Tasks.List"))
	mux.Handle("POST /api/tasks", web.Call[CreateRequest, Task](svc.Client(), "tasks", "Tasks.Create"))
	mux.Handle("POST /api/tasks/complete", web.Call[CompleteRequest, Task](svc.Client(), "tasks", "Tasks.Complete"))
	mux.Handle("POST /api/chat", web.Chat(agent.NewClient("organizer", svc.Client())))

	if c.Passwords == nil && c.Demo {
		c.Passwords = map[string]string{"alice": "alice-demo", "bob": "bob-demo"}
	}
	if len(c.Passwords) != 2 || c.Passwords["alice"] == "" || c.Passwords["bob"] == "" {
		return nil, fmt.Errorf("configure Alice and Bob passwords")
	}
	application.Init(app.Web(authenticate(c.Passwords, access, mux)))
	return application, nil
}
