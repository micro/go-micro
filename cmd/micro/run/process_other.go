//go:build !windows

package run

import (
	"os"
	"os/exec"
	"syscall"
)

func configureServiceProcess(_ *exec.Cmd) {}

func signalServiceProcess(p *os.Process) error {
	return p.Signal(syscall.SIGTERM)
}
