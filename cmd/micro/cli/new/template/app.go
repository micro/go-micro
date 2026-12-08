package template

var MainApp = `package main

import (
 "{{.Dir}}/handler"
 _ "embed"
 "log"
 "net/http"

 "go-micro.dev/v6/agent"
 "go-micro.dev/v6/app"
 "go-micro.dev/v6/service"
 "go-micro.dev/v6/web"
)

//go:embed index.html
var page []byte

func main() {
 svc := service.New(service.Name("{{lower .Alias}}"), service.Address("127.0.0.1:0"))
 if err := svc.Handle(handler.New()); err != nil { log.Fatal(err) }
 assistant := agent.New(
  agent.Name("{{lower .Alias}}-assistant"),
  agent.Services("{{lower .Alias}}"),
  agent.Prompt("Help the user. Use the greeting service when asked to greet someone."),
 )
 mux := http.NewServeMux()
 mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
  w.Header().Set("Content-Type", "text/html; charset=utf-8")
  _, _ = w.Write(page)
 })
 mux.Handle("POST /api/hello", web.Call[handler.Request, handler.Response](svc.Client(), "{{lower .Alias}}", "{{title .Alias}}.Call"))
 chat := web.Chat(agent.NewClient(assistant.Name(), svc.Client()))
 mux.HandleFunc("POST /api/chat", func(w http.ResponseWriter, r *http.Request) {
  if assistant.Options().APIKey == "" && assistant.Options().BaseURL == "" {
   http.Error(w, "Configure a model provider key (for example OPENAI_API_KEY) or MICRO_AI_BASE_URL, then restart. The greeting service works without a model.", http.StatusServiceUnavailable)
   return
  }
  chat.ServeHTTP(w, r)
 })
 application := app.New(
  app.Name("{{lower .Alias}}"),
  app.Services(svc),
  app.Agents(assistant),
  app.Web(mux),
 )
 if err := application.Start(); err != nil { log.Fatal(err) }
 log.Printf("Open http://%s", application.Options().Address)
 if err := application.Run(); err != nil { log.Fatal(err) }
}
`

var AppHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{title .Alias}}</title>
<style>
*{box-sizing:border-box}body{margin:0;background:#f7f8fa;color:#17202a;font:16px/1.5 system-ui,sans-serif}main{max-width:680px;margin:48px auto;padding:0 20px}section{background:white;border:1px solid #dce1e5;border-radius:12px;padding:24px;margin:20px 0}h1,h2{line-height:1.2}h2{font-size:20px}label{display:block;margin-bottom:8px}input,button{font:inherit;padding:10px 12px;border:1px solid #bcc5cd;border-radius:6px}input{width:100%;min-width:0}button{margin-top:12px;background:#176b45;color:white;border:0;cursor:pointer}button:disabled{opacity:.6}output{display:block;white-space:pre-wrap;overflow-wrap:anywhere;margin-top:16px}p{color:#536170}
</style>
</head>
<body><main>
<h1>{{title .Alias}}</h1>
<p>A service and an agent, in one application.</p>
<section><h2>Call the service</h2>
<form id="hello"><label for="name">Your name</label><input id="name" name="name" value="Alice" required maxlength="100"><button>Say hello</button><output aria-live="polite"></output></form>
</section>
<section><h2>Ask the agent</h2><p>The agent can use the same greeting service. Configure a model provider to enable it.</p>
<form id="chat"><label for="message">Message</label><input id="message" name="message" placeholder="Greet Alice" required maxlength="4000"><button>Send</button><output aria-live="polite"></output></form>
</section>
</main><script>
function connect(id, url, result) {
 const form = document.getElementById(id);
 form.addEventListener('submit', async event => {
  event.preventDefault();
  const button = form.querySelector('button'), output = form.querySelector('output');
  button.disabled = true; output.textContent = 'Working…';
  try {
   const response = await fetch(url, {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify(Object.fromEntries(new FormData(form)))});
   if (!response.ok) throw new Error(await response.text());
   output.textContent = result(await response.json());
  } catch (error) { output.textContent = error.message; }
  finally { button.disabled = false; }
 });
}
connect('hello', '/api/hello', data => data.msg);
connect('chat', '/api/chat', data => data.Reply);
</script></body></html>
`

var ReadmeApp = `# {{title .Alias}}

Run with micro run, then open http://127.0.0.1:8080.
You can also use go run . or build a single binary with go build .

The greeting form calls the service without a model. To use the agent, set a
supported provider key (for example OPENAI_API_KEY), then restart micro run.
MICRO_AI_PROVIDER, MICRO_AI_MODEL and MICRO_AI_BASE_URL configure the provider,
model and endpoint. Ask the agent to greet Alice.

- main.go assembles the service, agent and HTTP routes with app.New.
- handler/ defines the service operations used by both the UI and agent.
- index.html is the embedded browser interface.

This is a local, single-user starter with a shared agent conversation. It listens
on loopback and uses in-memory discovery within the app. Before hosting it for
others, add authentication and per-user sessions. The examples/app directory in
Go Micro demonstrates those access checks. Use app.Address to change the web
address and app.Registry to configure external discovery when needed.
`
