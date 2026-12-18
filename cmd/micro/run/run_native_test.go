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
