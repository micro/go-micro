"""One-off published native runtime probe; no model, no local module replace."""
import contextlib
import hashlib
import json
import os
import pathlib
import platform
import signal
import socket
import sys
import subprocess
import tempfile
import time
import urllib.request
import zipfile

sys.stdout.reconfigure(encoding="utf-8", errors="backslashreplace")
version = "v6.18.0"
root = pathlib.Path.cwd()
windows = platform.system() == "Windows"
arch = {"amd64": "amd64", "x86_64": "amd64", "arm64": "arm64", "aarch64": "arm64"}[platform.machine().lower()]
asset = f"micro_windows_{arch}.zip" if windows else f"micro_darwin_{arch}.tar.gz"
url = f"https://github.com/micro/go-micro/releases/download/{version}/"
with tempfile.TemporaryDirectory(prefix="micro-native-") as temp, contextlib.ExitStack() as cleanup:
    base = pathlib.Path(temp)
    archive = base / asset
    sums = base / "checksums.txt"
    for dest, remote in [(archive, asset), (sums, "go-micro_6.18.0_checksums.txt")]:
        with urllib.request.urlopen(url + remote, timeout=60) as response, dest.open("wb") as out:
            out.write(response.read())
    expected = {line.split()[-1].lstrip("*"): line.split()[0] for line in sums.read_text().splitlines() if line.strip()}
    assert hashlib.sha256(archive.read_bytes()).hexdigest() == expected[asset]
    print("PASS published native archive checksum:", asset, flush=True)
    env = os.environ.copy()
    for key in list(env):
        if key.startswith("MICRO_") or key in ("OPENAI_API_KEY", "ANTHROPIC_API_KEY", "OPENROUTER_API_KEY"):
            env.pop(key)
    for key in ("GOPATH", "GOCACHE"):
        env[key] = subprocess.check_output(["go", "env", key], text=True).strip()
    env.update(GOWORK="off", GOPROXY="https://proxy.golang.org", GOSUMDB="sum.golang.org", GONOSUMDB="", GOPRIVATE="", GONOPROXY="")
    home = base / "home"
    home.mkdir()
    env.update(HOME=str(home), USERPROFILE=str(home), XDG_CONFIG_HOME=str(home / "config"))
    bin_dir = base / "bin"
    bin_dir.mkdir()
    exe = bin_dir / ("micro.exe" if windows else "micro")
    if windows:
        with zipfile.ZipFile(archive) as z:
            names = [n for n in z.namelist() if pathlib.PurePosixPath(n).name == "micro.exe"]
            assert len(names) == 1, names
            exe.write_bytes(z.read(names[0]))
    else:
        subprocess.run(["sh", str(root / "scripts/install.sh")], env=dict(env, MICRO_VERSION=version, MICRO_INSTALL_DIR=str(bin_dir), MICRO_INSTALL_ARCHIVE=str(archive)), check=True, timeout=60)
    env["PATH"] = str(bin_dir) + os.pathsep + env["PATH"]
    output = subprocess.check_output([str(exe), "--version"], env=env, text=True, timeout=20)
    assert "6.18.0" in output, output
    print("PASS native install:", output, flush=True)
    print(subprocess.check_output(["go", "version", "-m", str(exe)], env=env, text=True, timeout=20), flush=True)
    subprocess.run([str(exe), "new", "hello"], cwd=base, env=env, check=True, timeout=240)
    project = base / "hello"
    module = json.loads(subprocess.check_output(["go", "list", "-m", "-json", "go-micro.dev/v6"], cwd=project, env=env, text=True, timeout=60))
    assert module["Version"] == version and not module.get("Replace"), module
    print("PASS published resolved module, no replace; initial pin is a known separate v6.18.0 defect", flush=True)
    # Explicitly link the opt-in registry plugin into the generated service.
    # This is a configured NATS test, not a default-discovery pass.
    main = project / "main.go"
    source = main.read_text(encoding="utf-8")
    assert source.count('import (') == 1
    main.write_text(source.replace('import (', 'import (\n\t_ "go-micro.dev/v6/cmd/defaults"', 1), encoding="utf-8")
    subprocess.run(["go", "mod", "tidy"], cwd=project, env=env, check=True, timeout=240)
    subprocess.run(["go", "install", "github.com/nats-io/nats-server/v2@v2.11.3"], env=dict(env, GOBIN=str(bin_dir)), check=True, timeout=240)
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        port = listener.getsockname()[1]
    nats_log = cleanup.enter_context((base / "nats.log").open("wb"))
    nats_exe = bin_dir / ("nats-server.exe" if windows else "nats-server")
    nats = subprocess.Popen([str(nats_exe), "-a", "127.0.0.1", "-p", str(port)], stdout=nats_log, stderr=subprocess.STDOUT)
    def stop_nats():
        if nats.poll() is None:
            nats.kill()
        nats.wait(timeout=10)
        print((base / "nats.log").read_text(encoding="utf-8", errors="replace"), flush=True)
    cleanup.callback(stop_nats)
    deadline = time.monotonic() + 15
    while time.monotonic() < deadline:
        assert nats.poll() is None, "NATS exited before readiness"
        try:
            with socket.create_connection(("127.0.0.1", port), timeout=1):
                break
        except OSError:
            time.sleep(0.1)
    else:
        raise RuntimeError("NATS readiness timeout")
    env.update(MICRO_REGISTRY="nats", MICRO_REGISTRY_ADDRESS=f"127.0.0.1:{port}")
    print("Testing explicitly configured local NATS discovery", flush=True)
    # Published Windows micro run cannot launch its extensionless child (#5124).
    # Bypass only that supervisor as a control; do not claim micro run passed.
    launch = [str(exe), "run", "--no-watch"]
    if windows:
        child = base / "hello.exe"
        subprocess.run(["go", "build", "-o", str(child), "."], cwd=project, env=env, check=True, timeout=240)
        launch = [str(child)]
        print("Windows direct service control (NOT micro run)", flush=True)
    log = base / "run.log"
    opts = {"creationflags": subprocess.CREATE_NEW_PROCESS_GROUP} if windows else {"start_new_session": True}
    with log.open("wb") as out:
        server = subprocess.Popen(launch, cwd=project, env=env, stdin=subprocess.DEVNULL, stdout=out, stderr=subprocess.STDOUT, **opts)
        try:
            deadline = time.monotonic() + 300
            last = ""
            while time.monotonic() < deadline:
                assert server.poll() is None, f"micro run exited: {server.returncode}"
                try:
                    reply = subprocess.run([str(exe), "call", "hello", "Hello.Call", '{"name":"Alice"}'], cwd=project, env=env, text=True, encoding="utf-8", errors="replace", stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=8)
                    last = reply.stdout
                    if reply.returncode == 0 and "Hello Alice" in last:
                        print("PASS real native service RPC:", last, flush=True)
                        break
                except subprocess.TimeoutExpired:
                    pass
                time.sleep(2)
            else:
                raise RuntimeError(f"native discovery/RPC timed out; last output: {last}")
            server.send_signal(signal.CTRL_BREAK_EVENT if windows else signal.SIGINT)
            server.wait(timeout=20)
            assert server.returncode == 0, f"shutdown exit {server.returncode}"
        finally:
            if server.poll() is None:
                if windows:
                    subprocess.run(["taskkill", "/PID", str(server.pid), "/T", "/F"], capture_output=True, timeout=20)
                else:
                    os.killpg(server.pid, signal.SIGKILL)
                server.wait(timeout=20)
            print(log.read_text(encoding="utf-8", errors="replace"), flush=True)
    assert "Deregistering node" in log.read_text(encoding="utf-8", errors="replace"), "deregistration not observed"
    print("PASS native graceful shutdown and deregistration", flush=True)
