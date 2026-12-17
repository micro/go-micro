#!/usr/bin/env python3
"""Run the documented service through RPC, HTTP, MCP and a Go agent.

Usage: python3 internal/harness/services.py /path/to/micro /path/to/nats-server [version]
Requires Go and a NATS server binary. Uses only loopback servers and a scripted
model; no provider credentials. Builds the Go examples directly from the docs.
"""
import contextlib
import http.server
import json
import os
import pty
from pathlib import Path
import socket
import signal
import select
import subprocess
import sys
import tempfile
import threading
import time
import urllib.error
import urllib.request

ROOT = Path(__file__).resolve().parents[2]
VERSION = sys.argv[3] if len(sys.argv) > 3 else ""
MICRO, NATS = map(lambda p: str(Path(p).resolve()), sys.argv[1:3])


def port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def post(url, body, token=None):
    headers = {"Content-Type": "application/json", "Accept": "application/json, text/event-stream"}
    if token:
        headers["Authorization"] = "Bearer " + token
    req = urllib.request.Request(url, json.dumps(body).encode(), headers)
    with urllib.request.urlopen(req, timeout=10) as r:
        return json.load(r)


def rpc(method, params=None):
    return {"jsonrpc": "2.0", "id": 1, "method": method, "params": params or {}}


def wait_port(number, process):
    for _ in range(100):
        if process.poll() is not None:
            raise RuntimeError(f"process exited: {process.args}")
        try:
            with socket.create_connection(("127.0.0.1", number), timeout=.1):
                return
        except OSError:
            time.sleep(.05)
    raise TimeoutError(f"port {number}")


def browser_app(url, configured):
    # Real headless Chromium, using the generated page's own JS and forms.
    from playwright.sync_api import sync_playwright, expect
    with sync_playwright() as p:
        browser = p.chromium.launch()
        try:
            for width, height in ((1280, 800), (390, 844)):
                page = browser.new_page(viewport={"width": width, "height": height})
                errors = []
                page.on("pageerror", lambda error: errors.append(str(error)))
                try:
                    page.goto(url, wait_until="load")
                    assert page.evaluate("document.documentElement.scrollWidth <= window.innerWidth"), width
                    page.locator("#name").fill("Bob")
                    page.get_by_role("button", name="Say hello").click()
                    expect(page.locator("#hello output")).to_have_text("Hello Bob", timeout=15000)
                    expect(page.locator("#hello button")).to_be_enabled()
                    page.locator("#message").fill("Greet Alice")
                    page.get_by_role("button", name="Send").click()
                    if configured:
                        expect(page.locator("#chat output")).to_have_text("Hello Alice", timeout=20000)
                    else:
                        expect(page.locator("#chat output")).to_contain_text("Configure a model provider", timeout=15000)
                    expect(page.locator("#chat button")).to_be_enabled()
                    assert page.evaluate("document.documentElement.scrollWidth <= window.innerWidth"), width
                    assert not errors, errors
                    print(f"PASS: Chromium {width}x{height}, service form and {'scripted agent' if configured else 'missing-model error'}", flush=True)
                finally:
                    page.close()
        finally:
            browser.close()


class Model(http.server.BaseHTTPRequestHandler):
    calls = 0
    weather_calls = 0
    followups = 0

    def log_message(self, *args):
        pass

    def do_POST(self):
        request = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        results = [m for m in request["messages"] if m["role"] == "tool"]
        weather = any(any(method in t["function"]["name"] for method in ("Weather_Call", "Helloapp_Call")) for t in request.get("tools", []))
        users = [m["content"] for m in request["messages"] if m["role"] == "user"]
        if users and users[-1] == "Which of those should I do first?":
            assert "What notes do I have?" in users[:-1], users
            assert any(m["role"] == "assistant" and "Review the release; Update the documentation." in (m.get("content") or "") for m in request["messages"]), request["messages"]
            Model.followups += 1
            message = {"role": "assistant", "content": "Start with the release review."}
        elif weather:
            names = [t["function"]["name"] for t in request["tools"]]
            assert not any("_Agent" in name for name in names), names
            if results:
                assert "Hello Alice" in json.dumps(results), results
                Model.weather_calls += 1
                message = {"role": "assistant", "content": "Hello Alice"}
            else:
                name = next(name for name in names if any(method in name for method in ("Weather_Call", "Helloapp_Call")))
                message = {"role": "assistant", "content": "", "tool_calls": [{"id": "weather01", "type": "function", "function": {"name": name, "arguments": '{"name":"Alice"}'}}]}
        elif results:
            assert "Review the release" in json.dumps(results), results
            Model.calls += 1
            message = {"role": "assistant", "content": "Review the release; Update the documentation."}
        else:
            name = next(t["function"]["name"] for t in request["tools"] if "Notes" in t["function"]["name"])
            message = {"role": "assistant", "content": "", "tool_calls": [{"id": "notes01", "type": "function", "function": {"name": name, "arguments": "{}"}}]}
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(json.dumps({"choices": [{"message": message}]}).encode())


with tempfile.TemporaryDirectory(prefix="micro-services-") as tmp, contextlib.ExitStack() as stack:
    work = Path(tmp)
    env = {k: v for k, v in os.environ.items() if not k.startswith("MICRO_") and not k.endswith("API_KEY")}
    env.update(HOME=tmp, XDG_CONFIG_HOME=tmp, GOFLAGS="-buildvcs=false -mod=mod")
    # Reuse build caches; the CLI's home/config remain isolated.
    for name in ("GOPATH", "GOCACHE"):
        env[name] = subprocess.check_output(["go", "env", name], text=True).strip()
    env["GOTOOLCHAIN"] = "go1.26.10"
    reg, api, mcp = port(), port(), port()
    env.update(MICRO_REGISTRY="nats", MICRO_REGISTRY_ADDRESS=f"127.0.0.1:{reg}")

    def start(args, cwd=None):
        log = open(work / f"process-{len(processes)}.log", "w+")
        p = subprocess.Popen(args, cwd=cwd or work, env=env, stdin=subprocess.DEVNULL, stdout=log, stderr=log)
        processes.append((p, log))
        return p

    processes = []

    def cleanup():
        for p, log in reversed(processes):
            p.terminate()
            try:
                p.wait(timeout=5)
            except subprocess.TimeoutExpired:
                p.kill()
                p.wait()
        if sys.exc_info()[0]:
            for p, log in processes:
                log.seek(0)
                print(log.read(), file=sys.stderr)
        for p, log in processes:
            log.close()

    stack.callback(cleanup)
    nats = start([NATS, "-a", "127.0.0.1", "-p", str(reg)])
    wait_port(reg, nats)
    module = f"module example.com/journey\n\ngo 1.26.0\nrequire go-micro.dev/v6 {VERSION or 'v6.0.0'}\n"
    if not VERSION:
        module += f"replace go-micro.dev/v6 => {ROOT}\n"
        (work / "go.sum").write_bytes((ROOT / "go.sum").read_bytes())
    (work / "go.mod").write_text(module)

    def build(doc, output):
        text = (ROOT / "internal/website/content/en/docs" / doc).read_text()
        if output == "assistant":
            text = text.split("## Standalone agent")[1]
        code = text.split("```go\n")[1].split("```")[0]
        code = code.replace('micro "go-micro.dev/v6"', 'micro "go-micro.dev/v6"\n _ "go-micro.dev/v6/cmd/defaults"')
        if output == "assistant":
            code = code.replace('micro "go-micro.dev/v6"', 'micro "go-micro.dev/v6"\n "go-micro.dev/v6/agent"\n "go-micro.dev/v6/client"\n "go-micro.dev/v6/registry"\n "go-micro.dev/v6/registry/nats"')
            code = code.replace('agent := micro.NewAgent("assistant",', 'reg := nats.NewNatsRegistry(registry.Addrs(os.Getenv("MICRO_REGISTRY_ADDRESS")))\n agent := micro.NewAgent("assistant",\n agent.Address("127.0.0.1:0"),\n agent.WithRegistry(reg),\n agent.WithClient(client.NewClient(client.Registry(reg))),')
        (work / "main.go").write_text(code)
        subprocess.run(["go", "build", "-o", str(work / output), "."], cwd=work, env=env, check=True)

    build("quickstart.md", "notes")
    notes = start([str(work / "notes"), "--server_address", "127.0.0.1:0"])
    for _ in range(30):
        call = subprocess.run([MICRO, "call", "notes", "Notes.List", "{}"], env=env, cwd=work, capture_output=True, text=True)
        if call.returncode == 0:
            break
        time.sleep(.1)
    assert call.returncode == 0 and "Review the release" in call.stdout, call.stderr
    print("PASS: documented Go service via real RPC and NATS discovery", flush=True)

    gateway = start([MICRO, "gateway", "--address", f"127.0.0.1:{api}", "--mcp-address", f"127.0.0.1:{mcp}", "--mcp-tool", "notes.Notes.List", "--auth", "--auth-token", "local-test-token"])
    wait_port(api, gateway)
    wait_port(mcp, gateway)
    url = f"http://127.0.0.1:{mcp}/mcp"
    for target, body in [(url, rpc("initialize")), (f"http://127.0.0.1:{api}/api/notes/Notes/List", {})]:
        try:
            post(target, body)
            raise AssertionError("unauthenticated request accepted")
        except urllib.error.HTTPError as e:
            assert e.code == 401, e.code
    assert "Review the release" in json.dumps(post(f"http://127.0.0.1:{api}/api/notes/Notes/List", {}, "local-test-token"))
    initialized = post(url, rpc("initialize", {"protocolVersion": "2025-03-26", "capabilities": {}, "clientInfo": {"name": "journey", "version": "1"}}), "local-test-token")
    assert "result" in initialized, initialized
    tools = post(url, rpc("tools/list"), "local-test-token")["result"]["tools"]
    assert [t["name"] for t in tools] == ["notes.Notes.List"], tools
    result = post(url, rpc("tools/call", {"name": "notes.Notes.List", "arguments": {}}), "local-test-token")
    assert "Review the release" in json.dumps(result), result
    denied = post(url, rpc("tools/call", {"name": "micro_registry_list", "arguments": {}}), "local-test-token")
    assert "error" in denied or denied.get("result", {}).get("isError"), denied
    print("PASS: HTTP and MCP initialize/list/call; shared token; excluded tools rejected", flush=True)

    requests = [rpc("initialize", {"protocolVersion": "2025-03-26", "capabilities": {}, "clientInfo": {"name": "journey", "version": "1"}}), rpc("tools/list"), rpc("tools/call", {"name": "notes.Notes.List", "arguments": {}})]
    stdio = subprocess.Popen([MICRO, "mcp", "serve", "--tool", "notes.Notes.List"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, env=env, cwd=work, text=True)
    replies = []
    try:
        for request in requests:
            stdio.stdin.write(json.dumps(request) + "\n")
            stdio.stdin.flush()
            assert select.select([stdio.stdout], [], [], 10)[0], "MCP response timed out"
            replies.append(json.loads(stdio.stdout.readline()))
            if request["method"] == "initialize":
                stdio.stdin.write(json.dumps({"jsonrpc": "2.0", "method": "notifications/initialized"}) + "\n")
                stdio.stdin.flush()
        assert "Review the release" in json.dumps(replies[-1]), replies
        assert [t["name"] for t in replies[1]["result"]["tools"]] == ["notes.Notes.List"]
    finally:
        stdio.stdin.close()
        try:
            stdio.wait(timeout=5)
        except subprocess.TimeoutExpired:
            stdio.kill()
            stdio.wait()
    print("PASS: independent stdio MCP client; clean protocol output", flush=True)

    occupied = subprocess.run([MICRO, "gateway", "--address", "127.0.0.1:0", "--mcp-address", f"127.0.0.1:{reg}"], env=env, cwd=work, capture_output=True, text=True, timeout=10)
    assert occupied.returncode != 0 and "address already in use" in occupied.stderr + occupied.stdout, (occupied.stdout, occupied.stderr)
    print("PASS: occupied MCP listener fails promptly instead of leaving a partial gateway", flush=True)

    gateway.send_signal(signal.SIGINT)
    gateway.wait(timeout=10)
    for number in (api, mcp):
        with socket.socket() as sock:
            sock.settimeout(1)
            assert sock.connect_ex(("127.0.0.1", number)) != 0, number
    print("PASS: gateway SIGINT exits and both listeners close", flush=True)

    model = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Model)
    stack.callback(model.server_close)
    stack.callback(model.shutdown)
    threading.Thread(target=model.serve_forever, daemon=True).start()
    env.update(OPENAI_API_KEY="test-key", MICRO_AI_BASE_URL=f"http://127.0.0.1:{model.server_port}")
    local = subprocess.run([MICRO, "chat", "--provider", "openai", "--yes", "--prompt", "What notes do I have?"], env=env, cwd=work, capture_output=True, text=True, timeout=20)
    assert local.returncode == 0 and "Review the release" in local.stdout, (local.stdout, local.stderr)
    print("PASS: local micro chat calls the running service (scripted model)", flush=True)
    build("agents.md", "assistant")
    assistant = start([str(work / "assistant")])
    for _ in range(30):
        listing = subprocess.run([MICRO, "list", "services"], env=env, cwd=work, capture_output=True, text=True)
        if "assistant" in listing.stdout:
            break
        time.sleep(.1)
    remote_env = {k: v for k, v in env.items() if k not in ("OPENAI_API_KEY", "MICRO_AI_BASE_URL")}
    remote = subprocess.run([MICRO, "chat", "--prompt", "What notes do I have?", "assistant"], env=remote_env, cwd=work, capture_output=True, text=True, timeout=20)
    assert remote.returncode == 0 and "Review the release" in remote.stdout, (remote.stdout, remote.stderr)
    assert Model.calls == 2, Model.calls
    print("PASS: documented custom Go agent; micro chat connects without client credentials", flush=True)

    # Verify that a remote agent retains history within one fresh CLI session.
    # The fixture answers the second question only when it sees the prior turn.
    followup = subprocess.run([MICRO, "chat", "--new", "assistant"],
                              input="What notes do I have?\nWhich of those should I do first?\nexit\n",
                              env=remote_env, cwd=work, capture_output=True, text=True, timeout=30)
    assert followup.returncode == 0 and "Review the release" in followup.stdout and "Start with the release review." in followup.stdout, (followup.stdout, followup.stderr)
    assert Model.calls == 3 and Model.followups == 1, (Model.calls, Model.followups)
    print("PASS: remote agent contextual follow-up in one CLI session (scripted model)", flush=True)

    if not VERSION:
        # Exercise agent switching in the real interactive terminal.
        master, slave = pty.openpty()
        chat = subprocess.Popen([MICRO, "chat", "--provider", "openai"],
                                stdin=slave, stdout=slave, stderr=slave, env=env, cwd=work)
        os.close(slave)
        transcript = bytearray()

        def expect(text):
            deadline = time.monotonic() + 15
            while time.monotonic() < deadline:
                if text.encode() in transcript:
                    transcript.clear()
                    return
                if select.select([master], [], [], .1)[0]:
                    transcript.extend(os.read(master, 65536))
            raise AssertionError(f"Missing {text!r}: {transcript.decode(errors='replace')}")

        def send(text):
            os.write(master, text.encode() + b"\r")

        try:
            expect("micro >")
            send("/agents")
            expect("Current: micro")
            send("/agent assistant")
            expect("assistant >")
            send("/agent missing-agent")
            expect('is not registered')
            send("/agent")
            expect("Current agent: assistant")
            send("/agent micro")
            expect("micro >")
            send("/exit")
            assert chat.wait(timeout=5) == 0
        finally:
            if chat.poll() is None:
                chat.kill()
                chat.wait()
            os.close(master)
        print("PASS: plain chat stays local; /agents lists; /agent switches and updates the prompt", flush=True)

    if not VERSION:
        env["MICRO_NEW_GO_MICRO_REPLACE"] = str(ROOT)
        subprocess.run([MICRO, "new", "weather", "--agent"], cwd=work, env=env, check=True, timeout=120)
        source = work / "weather" / "main.go"
        # Enable NATS for this test environment; the generated default uses mDNS.
        source.write_text(source.read_text().replace('"go-micro.dev/v6"', '"go-micro.dev/v6"\n _ "go-micro.dev/v6/cmd/defaults"'))
        env["MICRO_SERVER_ADDRESS"] = "127.0.0.1:0"
        # Holding the default gateway port proves plain run does not bind it.
        occupied_gateway = stack.enter_context(socket.socket())
        occupied_gateway.bind(("127.0.0.1", 8080))
        occupied_gateway.listen()
        weather = start([MICRO, "run"], cwd=source.parent)
        for _ in range(150):
            call = subprocess.run([MICRO, "call", "weather", "Weather.Call", '{"name":"Bob"}'], env=remote_env, cwd=work, capture_output=True, text=True, timeout=10)
            if call.returncode == 0:
                break
            time.sleep(.1)
        assert call.returncode == 0 and "Hello Bob" in call.stdout, (call.stdout, call.stderr)
        remote = subprocess.run([MICRO, "chat", "--prompt", "Greet Alice", "weather"], env=remote_env, cwd=work, capture_output=True, text=True, timeout=20)
        assert remote.returncode == 0 and "Hello Alice" in remote.stdout, (remote.stdout, remote.stderr)
        assert Model.weather_calls == 1, Model.weather_calls
        interactive = subprocess.run([MICRO, "chat", "--new", "weather"], input="Greet Alice\nexit\n", env=remote_env, cwd=work, capture_output=True, text=True, timeout=20)
        assert interactive.returncode == 0 and "Hello Alice" in interactive.stdout, (interactive.stdout, interactive.stderr)
        assert Model.weather_calls == 2, Model.weather_calls
        handler = source.parent / "handler" / "weather.go"
        handler.write_text(handler.read_text().replace('"Hello "', '"Hi "'))
        for _ in range(150):
            call = subprocess.run([MICRO, "call", "weather", "Weather.Call", '{"name":"Bob"}'], env=remote_env, cwd=work, capture_output=True, text=True, timeout=10)
            if call.returncode == 0 and "Hi Bob" in call.stdout:
                break
            time.sleep(.1)
        assert call.returncode == 0 and "Hi Bob" in call.stdout, (call.stdout, call.stderr)
        weather.send_signal(signal.SIGINT)
        weather.wait(timeout=10)
        listing = subprocess.run([MICRO, "list", "services"], env=remote_env, cwd=work, capture_output=True, text=True, timeout=10)
        assert "weather" not in listing.stdout, listing.stdout
        assert weather.returncode == 0, weather.returncode
        assert not list((work / "micro" / "run").glob("weather-*.pid")), "child PID file remains"
        for process, log in processes:
            if process is weather:
                log.flush()
                log.seek(0)
                output = log.read()
                assert "Watching for changes" in output, output
                assert "Dashboard" not in output and "Type a message" not in output and "Auth:" not in output, output
        print("PASS: micro new weather --agent; micro run without gateway/console, RPC, chat and Ctrl-C shutdown", flush=True)

        optional_port = port()
        optional = start([MICRO, "run", "--gateway", "--address", f"127.0.0.1:{optional_port}", "--no-watch"], cwd=source.parent)
        wait_port(optional_port, optional)
        for _ in range(150):
            call = subprocess.run([MICRO, "call", "weather", "Weather.Call", '{"name":"Bob"}'], env=remote_env, cwd=work, capture_output=True, text=True, timeout=10)
            if call.returncode == 0:
                break
            time.sleep(.1)
        assert call.returncode == 0 and "Hi Bob" in call.stdout, (call.stdout, call.stderr)
        assert "Hi Bob" in json.dumps(post(f"http://127.0.0.1:{optional_port}/api/weather/Weather/Call", {"name": "Bob"}))
        optional.send_signal(signal.SIGINT)
        optional.wait(timeout=10)
        assert optional.returncode == 0, optional.returncode
        print("PASS: hot reload updates RPC; explicit --gateway serves HTTP and stops cleanly", flush=True)

        # The app owns port 8080; release the deliberate conflict used above.
        occupied_gateway.close()
        subprocess.run([MICRO, "new", "helloapp", "--type=app"], cwd=work, env=env, check=True, timeout=120)
        appdir = work / "helloapp"
        binary = work / "helloapp-bin"
        subprocess.run(["go", "build", "-o", str(binary), "."], cwd=appdir, env=env, check=True, timeout=120)
        app_env = env.copy()
        for name in ("OPENAI_API_KEY", "MICRO_AI_BASE_URL"):
            env.pop(name, None)
        app = start([str(binary)], cwd=appdir)
        wait_port(8080, app)
        app_url = "http://127.0.0.1:8080"
        with urllib.request.urlopen(app_url, timeout=10) as page:
            html = page.read().decode()
            assert 'id="hello"' in html and 'id="chat"' in html, html
        assert post(app_url + "/api/hello", {"name": "Bob"})["msg"] == "Hello Bob"
        try:
            post(app_url + "/api/chat", {"message": "Greet Alice"})
            raise AssertionError("chat accepted without a model")
        except urllib.error.HTTPError as e:
            assert e.code == 503 and "Configure a model provider" in e.read().decode()
        browser_app(app_url, False)
        app.send_signal(signal.SIGINT)
        assert app.wait(timeout=10) == 0
        print("PASS: generated app serves HTML and real service HTTP without model; chat returns 503", flush=True)

        env.update(app_env)
        app = start([str(binary)], cwd=appdir)
        wait_port(8080, app)
        before = Model.weather_calls
        # Match the browser's JSON request, not an SSE client.
        req = urllib.request.Request(app_url + "/api/chat",
                                     json.dumps({"message": "Greet Alice"}).encode(),
                                     {"Content-Type": "application/json"})
        with urllib.request.urlopen(req, timeout=20) as response:
            result = json.load(response)
        assert result["Reply"] == "Hello Alice", result
        assert Model.weather_calls == before + 1, Model.weather_calls
        try:
            post(app_url + "/api/hello", {"name": "Bob", "unknown": True})
            raise AssertionError("invalid service request accepted")
        except urllib.error.HTTPError as e:
            assert e.code == 400, e.code
        before_browser = Model.weather_calls
        browser_app(app_url, True)
        assert Model.weather_calls == before_browser + 2, Model.weather_calls
        app.send_signal(signal.SIGINT)
        assert app.wait(timeout=10) == 0
        print("PASS: generated app agent HTTP calls the same greeting service (scripted model); bad JSON rejected; clean shutdown", flush=True)
