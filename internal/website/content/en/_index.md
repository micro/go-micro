---
title: Go Micro
description: A Go framework for apps, agents and services. RPC, service discovery, messaging, storage, and configuration for distributed applications.
params:
  body_class: micro-home
---

<div class="micro-landing">
<section class="micro-intro" aria-labelledby="intro-title">
<div>
<h1 id="intro-title">A Go framework for<br>apps, agents and services.</h1>
<p class="micro-lead">Build apps with a web interface, agents that use your services as tools, and services that communicate through RPC and messaging.</p>
<div class="micro-actions">
<a class="micro-button" href="/docs/quickstart.html">Get Started</a>
<a class="micro-button micro-button-secondary" href="https://github.com/micro/go-micro">GitHub</a>
</div>
<p class="micro-caption">Open source · Apache 2.0</p>
</div>
<figure class="micro-example" aria-label="Build with Go Micro">
<div class="micro-example-tabs" role="tablist" aria-label="Code examples" hidden>
<button id="tab-apps" type="button" role="tab" aria-controls="example-apps" aria-selected="true">Apps</button>
<button id="tab-agents" type="button" role="tab" aria-controls="example-agents" aria-selected="false" tabindex="-1">Agents</button>
<button id="tab-services" type="button" role="tab" aria-controls="example-services" aria-selected="false" tabindex="-1">Services</button>
<span aria-hidden="true">Go</span>
</div>
<div id="example-apps" class="micro-example-panel">
<h2 class="micro-example-label">Apps</h2>
{{< highlight go >}}
application := app.New(
	app.Name("tasks"),
	app.Services(tasks),
	app.Agents(organizer),
	app.Web(
		http.FileServer(http.Dir("ui")),
	),
)

err := application.Run()
if err != nil {
	log.Fatal(err)
}
{{< /highlight >}}
<p>Run the tasks service, organizer agent and your web UI together. See the other tabs for the service and agent.</p>
<a href="/docs/apps.html">Build an app →</a>
</div>
<div id="example-agents" class="micro-example-panel">
<h2 class="micro-example-label">Agents</h2>
{{< highlight go >}}
organizer := micro.NewAgent(
	"organizer",
	micro.AgentServices("tasks"),
	micro.AgentPrompt(
		"Help people manage tasks.",
	),
)

err := organizer.Run()
if err != nil {
	log.Fatal(err)
}
{{< /highlight >}}
<p>Give an agent access to your tasks service. Run it independently or include it in an app.</p>
<a href="/docs/agents.html#standalone-agent">Build an agent →</a>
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
<p>Implement your task operations in Go. Applications, other services and agents can call them.</p>
<a href="/docs/quickstart.html">Build a service →</a>
</div>
</figure>
</section>

<section class="micro-journey" aria-label="Explore the framework">
<ul class="micro-steps">
<li>
<h2>Apps</h2>
<p>Bring a web interface, agents and services together in one application. Share startup, discovery and shutdown.</p>
<a href="/docs/apps.html">Build an app →</a>
</li>
<li>
<h2>Agents</h2>
<p>Use models to answer questions and perform work. Your services provide the tools an agent can use.</p>
<a href="/docs/agents.html">Build an agent →</a>
</li>
<li>
<h2>Services</h2>
<p>Define your application's capabilities in Go. Connect them through RPC and messaging, with discovery built in.</p>
<a href="/docs/quickstart.html">Build a service →</a>
</li>
</ul>
<div class="micro-follow">
<p>Use each independently or compose them. The MCP gateway also makes your services available to external agents.</p>
<a href="/docs/guides/cli-gateway.html">Connect through MCP →</a>
</div>
</section>
</div>

<script src="/js/landing-examples.js" defer></script>
