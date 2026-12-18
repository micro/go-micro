package chat

import (
	"github.com/chzyer/readline"
	"golang.org/x/sys/windows"
)

// Readline v1.5.1's Windows restoration returns a non-nil syscall.Errno(0)
// on success, and its raw-mode helpers inspect last-error even after successful
// calls. Use the Windows wrappers that check the actual BOOL return value.
func configureChatTerminalMode(cfg *readline.Config) (func() error, error) {
	if cfg.FuncMakeRaw != nil || cfg.FuncExitRaw != nil {
		return nil, nil
	}
	fd := windows.Handle(readline.GetStdin())
	var original uint32
	if err := windows.GetConsoleMode(fd, &original); err != nil {
		// Redirected input is not a console; preserve readline's defaults.
		return nil, nil
	}
	var previous uint32
	var raw bool
	cfg.FuncMakeRaw = func() error {
		if err := windows.GetConsoleMode(fd, &previous); err != nil {
			return err
		}
		// Match readline's console input flags; retain its input event reader.
		mode := previous &^ (windows.ENABLE_ECHO_INPUT | windows.ENABLE_LINE_INPUT | windows.ENABLE_PROCESSED_INPUT)
		if err := windows.SetConsoleMode(fd, mode); err != nil {
			return err
		}
		raw = true
		return nil
	}
	cfg.FuncExitRaw = func() error {
		if !raw {
			return nil
		}
		if err := windows.SetConsoleMode(fd, previous); err != nil {
			return err
		}
		raw = false
		return nil
	}
	return func() error { return windows.SetConsoleMode(fd, original) }, nil
}
