package chat

import (
	"errors"
	"io"
	"syscall"
	"testing"
	"time"

	"github.com/chzyer/readline"
)

func testChatTerminal(t *testing.T) *chatTerminal {
	t.Helper()
	r, w := io.Pipe()
	t.Cleanup(func() { _ = w.Close() })
	terminal, err := newChatTerminalWithInput(&readline.Config{
		Prompt: "> ", Stdout: io.Discard, Stderr: io.Discard,
		FuncIsTerminal:     func() bool { return false },
		FuncMakeRaw:        func() error { return nil },
		FuncExitRaw:        func() error { return nil },
		FuncOnWidthChanged: func(func()) {},
	}, r, func() { _ = r.Close() })
	if err != nil {
		t.Fatal(err)
	}
	return terminal
}

func closeChatTerminal(t *testing.T, terminal *chatTerminal) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- terminal.Close() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("terminal close blocked")
	}
}

func TestChatTerminalCloseBeforeInput(t *testing.T) {
	for i := 0; i < 25; i++ {
		terminal := testChatTerminal(t)
		closeChatTerminal(t, terminal)
		if _, err := terminal.Readline(); !errors.Is(err, io.EOF) {
			t.Fatalf("read after close: %v", err)
		}
		if err := terminal.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestChatTerminalCloseDuringInput(t *testing.T) {
	terminal := testChatTerminal(t)
	done := make(chan error, 1)
	go func() { _, err := terminal.Readline(); done <- err }()
	select {
	case <-terminal.input.started:
	case <-time.After(3 * time.Second):
		t.Fatal("terminal did not begin reading")
	}
	closeChatTerminal(t, terminal)
	select {
	case err := <-done:
		if !errors.Is(err, io.EOF) {
			t.Fatalf("read error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("read did not terminate")
	}
}

// The Windows/non-pollable fallback must unblock the readline worker even
// when its underlying input has not returned. Release the fixture input after
// shutdown so the fallback's own reader goroutine can also exit.
func TestChatTerminalCloseFallback(t *testing.T) {
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	reader := readline.NewCancelableStdin(r)
	terminal, err := newChatTerminalWithInput(&readline.Config{
		Prompt: "> ", Stdout: io.Discard, Stderr: io.Discard,
		FuncIsTerminal:     func() bool { return false },
		FuncMakeRaw:        func() error { return nil },
		FuncExitRaw:        func() error { return nil },
		FuncOnWidthChanged: func(func()) {},
	}, reader, func() { _ = reader.Close() })
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := terminal.Readline(); done <- err }()
	select {
	case <-terminal.input.started:
	case <-time.After(3 * time.Second):
		t.Fatal("terminal did not begin reading")
	}
	closeChatTerminal(t, terminal)
	select {
	case err := <-done:
		if !errors.Is(err, io.EOF) {
			t.Fatalf("read error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("fallback read did not terminate")
	}
}

func TestRetryTerminalInterrupt(t *testing.T) {
	attempts := 0
	if err := retryTerminalInterrupt(func() error {
		attempts++
		if attempts < 3 {
			return syscall.EINTR
		}
		return nil
	}); err != nil || attempts != 3 {
		t.Fatalf("retry: attempts=%d err=%v", attempts, err)
	}
	attempts = 0
	if err := retryTerminalInterrupt(func() error {
		attempts++
		return syscall.EINTR
	}); !errors.Is(err, syscall.EINTR) || attempts != 5 {
		t.Fatalf("bounded retry: attempts=%d err=%v", attempts, err)
	}
	attempts = 0
	if err := retryTerminalInterrupt(func() error {
		attempts++
		return io.ErrClosedPipe
	}); !errors.Is(err, io.ErrClosedPipe) || attempts != 1 {
		t.Fatalf("non-interrupt error: attempts=%d err=%v", attempts, err)
	}
}
