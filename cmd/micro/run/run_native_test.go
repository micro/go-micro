package run

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestServiceBinaryPath(t *testing.T) {
	dir := t.TempDir()
	want := "hello-12345678"
	if runtime.GOOS == "windows" {
		want += ".exe"
	}
	if got := serviceBinaryPath(dir, "hello", "12345678"); got != filepath.Join(dir, want) {
		t.Fatalf("binary path = %q, want %q", got, filepath.Join(dir, want))
	}
}

// Build and launch real native executables, including the replacement binary
// used by reload. The tiny service exits on its own so this test does not
// depend on platform-specific signal delivery.
func TestServiceProcessNativeExecutable(t *testing.T) {
	dir := t.TempDir()
	project := filepath.Join(dir, "project")
	if err := os.Mkdir(project, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "go.mod"), []byte("module example.com/native\n\ngo 1.23\n"), 0644); err != nil {
		t.Fatal(err)
	}
	writeMain := func(version string) {
		t.Helper()
		src := "package main\nimport \"os\"\nfunc main() { if err := os.WriteFile(\"marker\", []byte(\"" + version + "\"), 0644); err != nil { panic(err) } }\n"
		if err := os.WriteFile(filepath.Join(project, "main.go"), []byte(src), 0644); err != nil {
			t.Fatal(err)
		}
	}
	waitMarker := func(want string) {
		t.Helper()
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			if got, err := os.ReadFile(filepath.Join(project, "marker")); err == nil && string(got) == want {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("native executable did not write marker %q", want)
	}
	// Use the discovery path as well as the launcher. Initial configured and
	// auto-discovered services use the same binary naming helper.
	writeMain("first")
	services := discoverNewServices(dir, nil, dir, dir, dir, nil, 0)
	if len(services) != 1 {
		t.Fatalf("discovered %d services, want 1", len(services))
	}
	s := services[0]
	t.Cleanup(s.stop)
	if err := s.start(dir); err != nil {
		t.Fatal(err)
	}
	waitMarker("first")
	writeMain("second")
	if err := s.reload(dir); err != nil {
		t.Fatal(err)
	}
	waitMarker("second")
	s.stop()
	if _, err := os.Stat(s.pidFile); !os.IsNotExist(err) {
		t.Fatalf("PID file was not removed: %v", err)
	}
}


// TestServiceProcessGracefulStop exercises real, still-running executables.
// On Windows the wrapper runs this test in a fresh shared console so that
// signal delivery does not depend on the CI runner having a console.
func TestServiceProcessGracefulStop(t *testing.T) {
	if runtime.GOOS == "windows" && os.Getenv("MICRO_TEST_STOP_CONSOLE") != "1" {
		t.Skip("run by TestServiceProcessGracefulStopWindows")
	}
	dir := t.TempDir()
	project := filepath.Join(dir, "project")
	if err := os.Mkdir(project, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "go.mod"), []byte("module example.com/livestop\n\ngo 1.23\n"), 0644); err != nil {
		t.Fatal(err)
	}
	const src = `package main

import (
	"os"
	"os/signal"
	"syscall"
	"time"
)

func write(name, value string) {
	if err := os.WriteFile(name, []byte(value), 0644); err != nil {
		panic(err)
	}
}

func main() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	write("ready", "yes")
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case sig := <-ch:
			write("stopped", sig.String())
			return
		case <-tick.C:
			if _, err := os.Stat("ping"); err == nil {
				write("pong", "yes")
			}
		}
	}
}
`
	if err := os.WriteFile(filepath.Join(project, "main.go"), []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	bin := serviceBinaryPath(dir, "live", "test")
	makeService := func(name, workdir string) *serviceProcess {
		return &serviceProcess{
			name: name, dir: workdir, binPath: bin,
			pidFile: filepath.Join(dir, name+".pid"),
			logFile: filepath.Join(dir, name+".log"),
		}
	}
	waitFile := func(path string) {
		t.Helper()
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			if _, err := os.Stat(path); err == nil {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("child did not write %s", path)
	}
	first := makeService("first", project)
	t.Cleanup(first.stop)
	if err := first.start(dir); err != nil {
		t.Fatal(err)
	}
	waitFile(filepath.Join(project, "ready"))

	otherDir := filepath.Join(dir, "other")
	if err := os.Mkdir(otherDir, 0755); err != nil {
		t.Fatal(err)
	}
	other := makeService("other", otherDir)
	t.Cleanup(other.stop)
	if err := other.launch(dir); err != nil {
		t.Fatal(err)
	}
	waitFile(filepath.Join(otherDir, "ready"))

	checkStop := func(s *serviceProcess) {
		t.Helper()
		s.stop()
		if s.cmd.ProcessState == nil || !s.cmd.ProcessState.Success() {
			t.Fatalf("%s did not exit normally: %v", s.name, s.cmd.ProcessState)
		}
		got, err := os.ReadFile(filepath.Join(s.dir, "stopped"))
		if err != nil || len(got) == 0 {
			t.Fatalf("%s did not observe a shutdown signal: %q, %v", s.name, got, err)
		}
		t.Logf("%s received %q and exited normally", s.name, got)
		if _, err := os.Stat(s.pidFile); !os.IsNotExist(err) {
			t.Fatalf("%s PID file was not removed: %v", s.name, err)
		}
	}
	checkStop(first)
	// A targeted stop must not interrupt a sibling service on the same console.
	if err := os.WriteFile(filepath.Join(otherDir, "ping"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	waitFile(filepath.Join(otherDir, "pong"))
	if _, err := os.Stat(filepath.Join(otherDir, "stopped")); !os.IsNotExist(err) {
		t.Fatalf("sibling stopped with first service: %v", err)
	}
	checkStop(other)
}
