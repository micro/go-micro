package chat

import (
	"errors"
	"io"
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
