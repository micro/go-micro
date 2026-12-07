package app

import (
	"context"
	"net/http"

	"go-micro.dev/v6/agent"
	"go-micro.dev/v6/broker"
	"go-micro.dev/v6/registry"
	"go-micro.dev/v6/server"
	"go-micro.dev/v6/service"
)

type Options struct {
	Name     string
	Address  string
	Context  context.Context
	Registry registry.Registry
	Broker   broker.Broker
	Services []service.Service
	Agents   []agent.Agent
	Web      http.Handler
	Wrappers []server.HandlerWrapper
}
type Option func(*Options)

func Name(n string) Option                { return func(o *Options) { o.Name = n } }
func Address(a string) Option             { return func(o *Options) { o.Address = a } }
func Context(c context.Context) Option    { return func(o *Options) { o.Context = c } }
func Registry(r registry.Registry) Option { return func(o *Options) { o.Registry = r } }
func Broker(b broker.Broker) Option       { return func(o *Options) { o.Broker = b } }
func Services(s ...service.Service) Option {
	return func(o *Options) { o.Services = append(o.Services, s...) }
}
func Agents(a ...agent.Agent) Option { return func(o *Options) { o.Agents = append(o.Agents, a...) } }

// WrapHandler applies RPC middleware to services and agent hosts.
func WrapHandler(w ...server.HandlerWrapper) Option {
	return func(o *Options) { o.Wrappers = append(o.Wrappers, w...) }
}

// Web supplies ordinary HTTP routing and assets; only its routes are public.
func Web(h http.Handler) Option { return func(o *Options) { o.Web = h } }
