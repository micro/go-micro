package chat

import (
	"bytes"
	"errors"
	"fmt"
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
	// Diagnostic only: can a thread-scoped native cancellation interrupt
	// readline's real event reader without injecting or consuming a key?
	thread := make(chan uint32, 1)
	readDone := make(chan error, 1)
	releaseThread := make(chan struct{})
	defer close(releaseThread)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		thread <- windows.GetCurrentThreadId()
		var buf [16]byte
		_, err := readline.NewRawReader().Read(buf[:])
		readDone <- err
		<-releaseThread
	}()
	handle, err := windows.OpenThread(windows.THREAD_TERMINATE, false, <-thread)
	if err != nil {
		fail("open reader thread: %v", err)
	}
	defer windows.CloseHandle(handle)
	cancelIO := windows.NewLazySystemDLL("kernel32.dll").NewProc("CancelSynchronousIo")
	if err := cancelIO.Find(); err != nil {
		fail("resolve CancelSynchronousIo: %v", err)
	}
	probeDeadline := time.Now().Add(3 * time.Second)
	for {
		select {
		case err := <-readDone:
			if err == nil {
				fail("raw reader returned an unexpected key")
			}
			report(fmt.Sprintf("PASS: thread cancellation released raw reader: %v", err))
			return
		default:
		}
		if time.Now().After(probeDeadline) {
			fail("native cancellation did not release raw reader")
		}
		ret, _, callErr := cancelIO.Call(uintptr(handle))
		if ret == 0 && !errors.Is(callErr, windows.ERROR_NOT_FOUND) {
			fail("CancelSynchronousIo: %v", callErr)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
