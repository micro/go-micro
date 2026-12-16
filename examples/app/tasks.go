package main

import (
	"context"
	"crypto/subtle"
	"sort"
	"strings"
	"sync"

	"go-micro.dev/v6/errors"
	"go-micro.dev/v6/metadata"
)

type Task struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

type ListRequest struct{}
type ListResponse struct {
	Tasks []Task `json:"tasks"`
}
type CreateRequest struct {
	Title string `json:"title"`
}
type CompleteRequest struct {
	ID int `json:"id"`
}

// Tasks is the only implementation of task operations. Both the UI and agent
// reach these methods through Go Micro's client.
type Tasks struct {
	access string
	mu     sync.Mutex
	next   int
	items  map[int]Task
	owners map[int]string
}

func (t *Tasks) List(ctx context.Context, req *ListRequest, rsp *ListResponse) error {
	user, valid := t.user(ctx)
	if !valid {
		return errors.Unauthorized("tasks", "Sign in required")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	rsp.Tasks = make([]Task, 0, len(t.items))
	for id, task := range t.items {
		if t.owners[id] != user {
			continue
		}
		rsp.Tasks = append(rsp.Tasks, task)
	}
	sort.Slice(rsp.Tasks, func(i, j int) bool { return rsp.Tasks[i].ID < rsp.Tasks[j].ID })
	return nil
}

func (t *Tasks) Create(ctx context.Context, req *CreateRequest, rsp *Task) error {
	user, valid := t.user(ctx)
	if !valid {
		return errors.Unauthorized("tasks", "Sign in required")
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || len(title) > 200 {
		return errors.BadRequest("tasks", "Title must be 1–200 bytes")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.items == nil {
		t.items = make(map[int]Task)
		t.owners = make(map[int]string)
	}
	t.next++
	*rsp = Task{ID: t.next, Title: title}
	t.items[rsp.ID] = *rsp
	t.owners[rsp.ID] = user
	return nil
}

func (t *Tasks) Complete(ctx context.Context, req *CompleteRequest, rsp *Task) error {
	user, valid := t.user(ctx)
	if !valid {
		return errors.Unauthorized("tasks", "Sign in required")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	task, ok := t.items[req.ID]
	if !ok || t.owners[req.ID] != user {
		return errors.NotFound("tasks", "Task not found")
	}
	task.Done = true
	t.items[req.ID] = task
	*rsp = task
	return nil
}

// The local RPC boundary accepts identity only from this app's authenticated
// bridge. A caller knowing a username cannot impersonate it over RPC.
func (t *Tasks) user(ctx context.Context) (string, bool) {
	user, _ := metadata.Get(ctx, "tasks-user")
	access, _ := metadata.Get(ctx, "tasks-access")
	return user, user != "" && t.access != "" && subtle.ConstantTimeCompare([]byte(access), []byte(t.access)) == 1
}
