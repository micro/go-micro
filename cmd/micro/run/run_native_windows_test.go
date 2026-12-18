package run

import (
	"context"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestServiceProcessGracefulStopWindows(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestServiceProcessGracefulStop$", "-test.v", "-test.timeout=90s")
	cmd.Env = append(os.Environ(), "MICRO_TEST_STOP_CONSOLE=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("fresh console test failed: %v\n%s", err, out)
	}
	t.Logf("%s", out)
}
