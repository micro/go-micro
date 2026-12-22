---
title: Go Micro
description: A Go framework for services, agents and apps. RPC, service discovery, messaging, storage, and configuration for distributed applications.
params:
  body_class: micro-home
---

<div class="micro-landing">
<section class="micro-intro" aria-labelledby="intro-title">
<div>
<h1 id="intro-title">A Go framework for<br>services, agents and apps.</h1>
<p class="micro-lead">Build Go services with RPC, discovery and messaging. Add agents that use your services as tools, or bring them together in a web app. No model is required to run a service.</p>
<div class="micro-actions">
<a class="micro-button" href="/docs/quickstart.html">Get Started</a>
<a class="micro-button micro-button-secondary" href="https://github.com/micro/go-micro">GitHub</a>
</div>
<p class="micro-caption">Open source · Apache 2.0</p>
<p class="micro-caption">Services and agents are available in <a href="https://github.com/micro/go-micro/releases/tag/v6.18.0">v6.18.0</a>. The app package and app scaffold are a preview from current source.</p>
</div>
<figure class="micro-example" aria-label="Build with Go Micro">
<div class="micro-example-tabs" role="tablist" aria-label="Code examples" hidden>
<button id="tab-services" type="button" role="tab" aria-controls="example-services" aria-selected="true">Services</button>
<button id="tab-agents" type="button" role="tab" aria-controls="example-agents" aria-selected="false" tabindex="-1">Agents</button>
<button id="tab-apps" type="button" role="tab" aria-controls="example-apps" aria-selected="false" tabindex="-1">Apps</button>
<span aria-hidden="true">Go</span>
</div>
<div id="example-services" class="micro-example-panel">
<h2 class="micro-example-label">Services</h2>
{{< highlight go >}}
tasks := micro.NewService("tasks")

err := tasks.Handle(new(Tasks))
if err != nil {
	log.Fatal(err)
}

err = tasks.Run()
if err != nil {
	log.Fatal(err)
}
{{< /highlight >}}
<p>Implement your task operations in Go. Applications, other services and agents can call them. Follow the quickstart for a complete, runnable service on v6.18.0.</p>
<a href="/docs/quickstart.html">Build a service →</a>
</div>
<div id="example-agents" class="micro-example-panel">
<h2 class="micro-example-label">Agents</h2>
{{< highlight go >}}
helper := micro.NewAgent("helper")

err := helper.Run()
if err != nil {
	log.Fatal(err)
}
{{< /highlight >}}
<p>Agents discover services as tools by default. Add instructions or restrict services when you need to.</p>
<a href="/docs/agents.html#standalone-agent">Build an agent →</a>
</div>
<div id="example-apps" class="micro-example-panel">
<h2 class="micro-example-label">Apps</h2>
{{< highlight go >}}
application := app.New(
	app.Services(tasks),
	app.Agents(helper),
)

err := application.Run()
if err != nil {
	log.Fatal(err)
}
{{< /highlight >}}
<p>Run your service and agent together. Serve your frontend from ui, with service and chat routes included. Current-source preview, not in v6.18.0.</p>
<a href="/docs/apps.html">Build an app →</a>
</div>
</figure>
</section>

<section class="micro-journey" aria-label="Explore the framework">
<ul class="micro-steps">
<li>
<h2>Services</h2>
<p>Define your application's capabilities in Go. Connect them through RPC and messaging, with discovery built in.</p>
<a href="/docs/quickstart.html">Build a service →</a>
</li>
<li>
<h2>Agents</h2>
<p>Use models to answer questions and perform work. Your services provide the tools an agent can use.</p>
<a href="/docs/agents.html">Build an agent →</a>
</li>
<li>
<h2>Apps</h2>
<p>Bring a web interface, agents and services together in one application. Share startup, discovery and shutdown. Current-source preview.</p>
<a href="/docs/apps.html">Build an app →</a>
</li>
</ul>
<div class="micro-follow">
<p>Start with a service; no model is required. Add an agent when you need one, or expose the service to external agents through the MCP gateway.</p>
<a href="/docs/guides/cli-gateway.html">Connect through MCP →</a>
</div>
</section>
</div>

<script src="/js/landing-examples.js" defer></script>
