package chat

import (
	"errors"
	"io"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/chzyer/readline"
	"github.com/muesli/cancelreader"
)

// terminalInput provides a startup barrier for readline v1.5.1: its terminal
// worker registers with the wait group inside the goroutine, before reading.
type terminalInput struct {
	io.ReadCloser
	started chan struct{}
	once    sync.Once
}

func (i *terminalInput) Read(p []byte) (int, error) {
	i.once.Do(func() { close(i.started) })
	return i.ReadCloser.Read(p)
}

// chatTerminal owns its input reader but not the process's standard input.
// Serialize shutdown with reads so the deferred raw-mode restoration finishes
// before closing the terminal. This also protects password-mode transitions.
type chatTerminal struct {
	*readline.Instance
	input     *terminalInput
	cancel    func()
	readMu    sync.Mutex
	closing   atomic.Bool
	closeOnce sync.Once
	closeErr  error
	restore   func() error
}

func newChatTerminal(cfg *readline.Config) (terminal *chatTerminal, err error) {
	// Keep an independent snapshot for final shutdown. Readline ignores errors
	// from its per-read raw-mode restoration, including interrupted ioctls.
	// Do not override custom raw-mode hooks supplied by a caller.
	if cfg.FuncMakeRaw == nil && cfg.FuncExitRaw == nil && readline.IsTerminal(readline.GetStdin()) {
		fd := readline.GetStdin()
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
		defer func() {
			if terminal != nil {
				terminal.restore = func() error {
					return retryTerminalInterrupt(func() error { return readline.Restore(fd, state) })
				}
			}
		}()
	}
	// Use a pollable reader on Unix, so cancellation does not leave a goroutine
	// blocked on stdin. Preserve readline's console input behavior on Windows
	// and on platforms where the pollable reader is unavailable.
	switch runtime.GOOS {
	case "linux", "darwin", "freebsd", "netbsd", "openbsd", "dragonfly":
		if f, ok := readline.Stdin.(*os.File); ok {
			if reader, err := cancelreader.NewReader(f); err == nil {
				return newChatTerminalWithInput(cfg, reader, func() { reader.Cancel() })
			}
		}
	}
	reader := readline.NewCancelableStdin(readline.Stdin)
	return newChatTerminalWithInput(cfg, reader, func() { _ = reader.Close() })
}

// Bound retries if a terminal ioctl is interrupted by a signal.
func retryTerminalInterrupt(fn func() error) error {
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		err = fn()
		if !errors.Is(err, syscall.EINTR) {
			return err
		}
	}
	return err
}

func newChatTerminalWithInput(cfg *readline.Config, reader io.ReadCloser, cancel func()) (*chatTerminal, error) {
	// Conversation history belongs to the chat store; readline must not own
	// a separate history file because its operation is stopped by input EOF.
	if cfg.HistoryFile != "" {
		cancel()
		_ = reader.Close()
		return nil, errors.New("chat terminal uses in-memory readline history")
	}
	input := &terminalInput{ReadCloser: reader, started: make(chan struct{})}
	cfg.Stdin = input
	instance, err := readline.NewEx(cfg)
	if err != nil {
		cancel()
		_ = reader.Close()
		return nil, err
	}
	return &chatTerminal{Instance: instance, input: input, cancel: cancel}, nil
}

func (t *chatTerminal) Readline() (string, error) {
	t.readMu.Lock()
	defer t.readMu.Unlock()
	if t.closing.Load() {
		return "", io.EOF
	}
	return t.Instance.Readline()
}

func (t *chatTerminal) ReadPassword(prompt string) ([]byte, error) {
	t.readMu.Lock()
	defer t.readMu.Unlock()
	if t.closing.Load() {
		return nil, io.EOF
	}
	return t.Instance.ReadPassword(prompt)
}

func (t *chatTerminal) Close() error {
	t.closeOnce.Do(func() {
		t.closing.Store(true)
		t.cancel()
		// If no input was ever requested, wake the worker after canceling
		// its reader. This cannot consume a key, and establishes that its
		// WaitGroup.Add has completed before the library's Close calls Wait.
		select {
		case <-t.input.started:
		default:
			t.Terminal.KickRead()
			<-t.input.started
		}
		t.readMu.Lock()
		defer t.readMu.Unlock()
		// The operation has no history file. Let input EOF terminate it,
		// rather than Instance.Close injecting another EOF into its one-slot
		// error channel and potentially blocking the operation's own EOF send.
		t.closeErr = errors.Join(t.Terminal.Close(), t.input.Close())
		if t.restore != nil {
			t.closeErr = errors.Join(t.closeErr, t.restore())
		}
	})
	return t.closeErr
}
