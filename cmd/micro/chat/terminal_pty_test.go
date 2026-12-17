package chat

import (
	"context"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"testing"
	"time"

	"go-micro.dev/v6/store"
)

// Exercise session.interactive in a child process with a real PTY. No model
// provider is configured or invoked. The parent sends cancellation only after
// observing raw mode, then checks that the original terminal mode is restored.
func TestInteractiveTerminalCancellationPTY(t *testing.T) {
	if mode := os.Getenv("MICRO_TEST_PTY_CANCEL"); mode != "" {
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
		defer stop()
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		if mode == "early" {
			cancel()
		}
		s := &session{state: store.NewMemoryStore(), id: "pty-test", project: t.TempDir()}
		defer s.state.Close()
		if err := s.interactive(ctx); err != context.Canceled {
			t.Fatalf("interactive cancellation: %v", err)
		}
		return
	}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("PTY harness requires Linux or macOS")
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("Python 3 is required for the PTY harness")
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, "-c", interactiveCancellationProbe, binary)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("PTY cancellation: %v\n%s", err, out)
	}
	t.Logf("%s", out)
}

const interactiveCancellationProbe = `
import fcntl, os, pty, select, signal, struct, subprocess, sys, termios, time
for mode in ("early", "active", "partial"):
    master, slave = pty.openpty()
    fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 80, 0, 0))
    before = termios.tcgetattr(slave)
    output = bytearray()
    p = subprocess.Popen(
        [sys.argv[1], "-test.run=^TestInteractiveTerminalCancellationPTY$", "-test.timeout=12s"],
        stdin=slave, stdout=slave, stderr=slave,
        env=dict(os.environ, MICRO_TEST_PTY_CANCEL=mode))
    def drain():
        while select.select([master], [], [], 0)[0]:
            output.extend(os.read(master, 65536))
    try:
        if mode != "early":
            deadline = time.monotonic() + 5
            while termios.tcgetattr(slave)[3] & termios.ICANON:
                drain()
                assert p.poll() is None, "child exited before reading"
                assert time.monotonic() < deadline, "raw input did not start"
                time.sleep(0.01)
            if mode == "partial":
                # Cancel with a nonempty editing buffer, not just an empty prompt.
                os.write(master, b"xyz")
                deadline = time.monotonic() + 5
                while b"xyz" not in output:
                    drain()
                    assert p.poll() is None, "child exited while editing"
                    assert time.monotonic() < deadline, "partial input was not displayed"
                    time.sleep(0.01)
            p.send_signal(signal.SIGTERM)
        deadline = time.monotonic() + 8
        while p.poll() is None:
            drain()
            assert time.monotonic() < deadline, "child did not exit after cancellation"
            time.sleep(0.01)
        drain()
        assert p.returncode == 0, "child failed: %s" % p.returncode
        # Darwin marks PENDIN when switching back to canonical mode. A read
        # readiness query processes pending input and clears this kernel flag
        # (XNU ttyselect -> ttnread -> ttypend). Check every persistent setting
        # exactly after that query, without flushing or changing terminal state.
        if sys.platform == "darwin":
            select.select([slave], [], [], 0)
        after = termios.tcgetattr(slave)
        assert after == before, (mode, "terminal settings were not restored", before, after)
        print(mode + " PTY cancellation passed")
    except Exception:
        print(output.decode(errors="replace"), file=sys.stderr)
        raise
    finally:
        if p.poll() is None:
            p.kill()
            p.wait()
        os.close(master)
        os.close(slave)
`
