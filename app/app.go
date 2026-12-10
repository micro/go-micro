// Package app composes Go Micro services, hosted agents, and a web interface.
package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"go-micro.dev/v6/agent"
	"go-micro.dev/v6/broker"
	"go-micro.dev/v6/client"
	"go-micro.dev/v6/model"
	"go-micro.dev/v6/registry"
	"go-micro.dev/v6/selector"
	"go-micro.dev/v6/server"
	"go-micro.dev/v6/service"
	"go-micro.dev/v6/web"
)

// App owns the lifecycle of its services, agents and HTTP interface.
type App interface {
	Init(...Option)
	Options() Options
	Start() error
	Run() error
	Stop() error
	String() string
}

type application struct {
	mu        sync.Mutex
	lifecycle sync.Mutex
	done      chan struct{}
	stopErr   error
	opts      Options
	started   bool
	stopped   bool
	services  []service.Service
	broker    broker.Broker
	web       web.Service
	http      *http.Server
}

// New creates an app with in-memory discovery and a loopback web address.
// By default it serves ui assets and HTTP routes for its services and agents.
func New(opts ...Option) App {
	a := &application{done: make(chan struct{}), opts: Options{Name: "app", Address: "127.0.0.1:8080", Context: context.Background(), Registry: registry.NewMemoryRegistry(), Broker: broker.NewMemoryBroker()}}
	a.Init(opts...)
	return a
}

// Init configures the app before its first Start. A stopped app is not reusable.
func (a *application) Init(opts ...Option) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.started || a.stopped {
		return
	}
	for _, o := range opts {
		o(&a.opts)
	}
}
func (a *application) Options() Options {
	a.mu.Lock()
	defer a.mu.Unlock()
	o := a.opts
	o.Services = append([]service.Service(nil), o.Services...)
	o.Agents = append([]agent.Agent(nil), o.Agents...)
	o.Wrappers = append([]server.HandlerWrapper(nil), o.Wrappers...)
	return o
}
func (a *application) String() string { return "app" }

func (a *application) Start() (err error) {
	a.lifecycle.Lock()
	defer a.lifecycle.Unlock()
	a.mu.Lock()
	if a.stopped {
		a.mu.Unlock()
		return errors.New("app is stopped")
	}
	if a.started {
		a.mu.Unlock()
		return nil
	}
	a.started = true
	a.mu.Unlock()
	defer func() {
		if err != nil {
			a.stopErr = a.stop()
			err = errors.Join(err, a.stopErr)
			a.mu.Lock()
			a.stopped = true
			a.mu.Unlock()
			close(a.done)
		}
	}()
	if a.opts.Registry == nil || a.opts.Broker == nil || a.opts.Context == nil {
		return errors.New("app needs a registry, broker and context")
	}
	names := map[string]bool{}
	for _, s := range a.opts.Services {
		if s == nil || s.Name() == "" {
			return errors.New("app needs named services")
		}
		if names[s.Name()] {
			return fmt.Errorf("duplicate service %q", s.Name())
		}
		names[s.Name()] = true
	}
	for _, g := range a.opts.Agents {
		if g == nil || g.Name() == "" {
			return errors.New("app needs named agents")
		}
		if names[g.Name()] {
			return fmt.Errorf("duplicate agent %q", g.Name())
		}
		names[g.Name()] = true
		if model.New(g.Options().Provider) == nil {
			return fmt.Errorf("unknown provider %q", g.Options().Provider)
		}
		if g.Options().Services == nil {
			services := make([]string, 0, len(a.opts.Services))
			for _, s := range a.opts.Services {
				services = append(services, s.Name())
			}
			g.Init(agent.Services(services...))
		}
	}
	if err = a.opts.Broker.Connect(); err != nil {
		return err
	}
	a.broker = sharedBroker{a.opts.Broker}
	components := append([]service.Service(nil), a.opts.Services...)
	for _, g := range a.opts.Agents {
		host := service.New(service.Name(g.Name()), service.Address("127.0.0.1:0"), service.Store(g.Options().Store))
		if err = host.Client().Init(client.ContentType("application/json")); err != nil {
			return err
		}
		if err = host.Handle(g); err != nil {
			return err
		}
		components = append(components, host)
	}
	for _, s := range components {
		if err = s.Handle(resources{a.opts.Registry, a.broker, a.opts.Wrappers}); err != nil {
			return err
		}
		if err = s.Start(); err != nil {
			return err
		}
		a.services = append(a.services, s)
	}
	handler := a.opts.Web
	if handler == nil {
		handler = a.handler()
	}
	a.http = &http.Server{ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}
	a.web = web.NewService(web.Name(a.opts.Name+"-web"), web.Address(a.opts.Address), web.Registry(a.opts.Registry), web.Server(a.http), web.Handler(http.NewCrossOriginProtection().Handler(handler)))
	if err = a.web.Start(); err != nil {
		_ = a.http.Close()
		a.web = nil
		return err
	}
	a.mu.Lock()
	a.opts.Address = a.web.Options().Address
	a.mu.Unlock()
	return nil
}
func (a *application) Run() error {
	if err := a.Start(); err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(a.Options().Context, os.Interrupt, syscall.SIGTERM)
	defer cancel()
	select {
	case <-ctx.Done():
	case <-a.done:
	}
	return a.Stop()
}
func (a *application) Stop() error {
	a.lifecycle.Lock()
	defer a.lifecycle.Unlock()
	a.mu.Lock()
	if a.stopped {
		err := a.stopErr
		a.mu.Unlock()
		return err
	}
	a.stopped = true
	a.mu.Unlock()
	a.stopErr = a.stop()
	close(a.done)
	return a.stopErr
}
func (a *application) stop() error {
	var errs []error
	if a.web != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := a.http.Shutdown(ctx); err != nil {
			errs = append(errs, err)
			_ = a.http.Close()
		}
		cancel()
		// web.Stop closes its listener too; Shutdown has already closed it.
		if err := a.web.Stop(); err != nil && !errors.Is(err, net.ErrClosed) {
			errs = append(errs, err)
		}
	}
	for i := len(a.services) - 1; i >= 0; i-- {
		errs = append(errs, a.services[i].Stop())
	}
	if a.broker != nil {
		errs = append(errs, a.opts.Broker.Disconnect())
	}
	return errors.Join(errs...)
}

// Register is Go Micro's lifecycle registration hook, also used by agents.
// It receives the owned service options, without invoking CLI initialization.
type resources struct {
	registry registry.Registry
	broker   broker.Broker
	wrappers []server.HandlerWrapper
}

func (r resources) Register(o *service.Options) error {
	optsClient := []client.Option{}
	// Isolate the default selector before changing discovery for this app.
	if o.Client.Options().Selector == selector.DefaultSelector {
		optsClient = append(optsClient, client.Selector(selector.NewSelector(selector.Registry(r.registry))))
	}
	optsClient = append(optsClient, client.Registry(r.registry), client.Broker(r.broker))
	if err := o.Client.Init(optsClient...); err != nil {
		return err
	}
	opts := []server.Option{server.Registry(r.registry), server.Broker(r.broker)}
	for _, w := range r.wrappers {
		opts = append(opts, server.WrapHandler(w))
	}
	if err := o.Server.Init(opts...); err != nil {
		return err
	}
	o.Registry = r.registry
	o.Broker = r.broker
	return nil
}

// The app owns the connection. Individual servers must not disconnect it
// while other services are still finishing their shutdown hooks.
type sharedBroker struct{ broker.Broker }

func (sharedBroker) Connect() error    { return nil }
func (sharedBroker) Disconnect() error { return nil }
