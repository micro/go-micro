//go:build !windows

package chat

import "github.com/chzyer/readline"

// Keep an independent snapshot because readline ignores per-read restoration
// errors. Do not override custom raw-mode hooks supplied by callers.
func configureChatTerminalMode(cfg *readline.Config) (func() error, error) {
	fd := readline.GetStdin()
	if cfg.FuncMakeRaw != nil || cfg.FuncExitRaw != nil || !readline.IsTerminal(fd) {
		return nil, nil
	}
	var state *readline.State
	if err := retryTerminalInterrupt(func() error {
		var err error
		state, err = readline.GetState(fd)
		return err
	}); err != nil {
		return nil, err
	}
	raw := new(readline.RawMode)
	cfg.FuncMakeRaw = func() error { return retryTerminalInterrupt(raw.Enter) }
	cfg.FuncExitRaw = func() error { return retryTerminalInterrupt(raw.Exit) }
	return func() error {
		return retryTerminalInterrupt(func() error { return readline.Restore(fd, state) })
	}, nil
}
