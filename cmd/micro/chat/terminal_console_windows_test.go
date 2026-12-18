package chat

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/chzyer/readline"
	"golang.org/x/sys/windows"
)

const consoleProbeResult = "MICRO_TEST_WINDOWS_CONSOLE_RESULT"

// Launch without inherited standard handles: a fresh console is required, not
// the redirected input used by ordinary CI processes.
func TestNativeWindowsConsoleCancellation(t *testing.T) {
	result := filepath.Join(t.TempDir(), "result.txt")
	t.Setenv(consoleProbeResult, result)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	app, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		t.Fatal(err)
	}
	command, err := windows.UTF16PtrFromString(windows.ComposeCommandLine([]string{
		exe, "-test.run=^TestNativeWindowsConsoleChild$", "-test.timeout=20s",
	}))
	if err != nil {
		t.Fatal(err)
	}
	var startup windows.StartupInfo
	startup.Cb = uint32(unsafe.Sizeof(startup))
	var process windows.ProcessInformation
	if err := windows.CreateProcess(app, command, nil, nil, false, windows.CREATE_NEW_CONSOLE, nil, nil, &startup, &process); err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(process.Thread)
	defer windows.CloseHandle(process.Process)
	event, err := windows.WaitForSingleObject(process.Process, 25000)
	if err != nil || event != windows.WAIT_OBJECT_0 {
		_ = windows.TerminateProcess(process.Process, 1)
		_, _ = windows.WaitForSingleObject(process.Process, 5000)
		output, _ := os.ReadFile(result)
		t.Fatalf("console child did not finish: event=%d err=%v, %s", event, err, output)
	}
	var status uint32
	if err := windows.GetExitCodeProcess(process.Process, &status); err != nil {
		t.Fatal(err)
	}
	output, err := os.ReadFile(result)
	if err != nil || status != 0 || !bytes.Contains(output, []byte("PASS:")) {
		t.Fatalf("console child status=%d err=%v: %s", status, err, output)
	}
	t.Log(string(output))
}

func TestNativeWindowsConsoleChild(t *testing.T) {
	result := os.Getenv(consoleProbeResult)
	if result == "" {
		t.Skip("requires a fresh Windows console")
	}
	report := func(message string) {
		f, err := os.OpenFile(result, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		_, err = fmt.Fprintln(f, message)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	fail := func(format string, args ...any) {
		message := fmt.Sprintf(format, args...)
		report(message)
		t.Fatal(message)
	}
	fd := windows.Handle(os.Stdin.Fd())
	var before uint32
	if err := windows.GetConsoleMode(fd, &before); err != nil {
		fail("initial mode: %v", err)
	}
	// Closing before the first read must not start a native console read.
	early, err := newChatTerminal(&readline.Config{Prompt: "early > "})
	if err != nil {
		fail("early terminal: %v", err)
	}
	if err := early.Close(); err != nil {
		fail("early close: %v", err)
	}
	if _, err := early.Readline(); !errors.Is(err, io.EOF) {
		fail("read after early close: %v", err)
	}
	// Repeat on the same real console to catch residual readers consuming
	// subsequent sessions' input or retaining thread handles.
	for session := 0; session < 3; session++ {
		terminal, err := newChatTerminal(&readline.Config{Prompt: "probe > "})
		if err != nil {
			fail("new terminal: %v", err)
		}
		done := make(chan error, 1)
		go func() { _, err := terminal.Readline(); done <- err }()
		select {
		case <-terminal.input.started:
		case <-time.After(5 * time.Second):
			fail("input did not start")
		}
		deadline := time.Now().Add(5 * time.Second)
		for {
			var mode uint32
			if err := windows.GetConsoleMode(fd, &mode); err != nil {
				fail("raw mode: %v", err)
			}
			stack := make([]byte, 1<<20)
			n := runtime.Stack(stack, true)
			if mode&windows.ENABLE_LINE_INPUT == 0 && bytes.Contains(stack[:n], []byte("readline.(*RawReader).Read")) {
				break
			}
			if time.Now().After(deadline) {
				fail("raw console read not observed")
			}
			time.Sleep(10 * time.Millisecond)
		}
		closed := make(chan error, 1)
		go func() { closed <- terminal.Close() }()
		select {
		case err := <-closed:
			if err != nil {
				fail("close: %v", err)
			}
		case <-time.After(5 * time.Second):
			fail("close blocked")
		}
		select {
		case err := <-done:
			if !errors.Is(err, io.EOF) {
				fail("read error: %v", err)
			}
		case <-time.After(5 * time.Second):
			fail("read did not finish")
		}
		var after uint32
		if err := windows.GetConsoleMode(fd, &after); err != nil {
			fail("restored mode: %v", err)
		}
		if before != after {
			fail("console mode %x -> %x", before, after)
		}
		stack := make([]byte, 1<<20)
		n := runtime.Stack(stack, true)
		if bytes.Contains(stack[:n], []byte("readline.(*RawReader).Read")) {
			fail("underlying RawReader remains blocked after Close")
		}
	}
	report("PASS: early close and three native console cancellations with exact restoration and no remaining RawReader")
}
