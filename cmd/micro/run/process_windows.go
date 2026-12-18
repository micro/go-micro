package run

import (
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// Start each child in its own console process group. CTRL_BREAK_EVENT can
// target that group without interrupting the supervisor or sibling services.
func configureServiceProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP,
	}
}

func signalServiceProcess(p *os.Process) error {
	// os.Process.Signal does not support SIGTERM on Windows. Go translates
	// CTRL_BREAK_EVENT into os.Interrupt. Delivery requires a shared console;
	// callers retain the existing bounded kill fallback if it is unavailable.
	return windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(p.Pid))
}
