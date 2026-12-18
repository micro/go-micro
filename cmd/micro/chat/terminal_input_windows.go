package chat

import (
	"errors"
	"fmt"
	"io"
	"runtime"
	"sync"
	"time"

	"github.com/chzyer/readline"
	"golang.org/x/sys/windows"
)

var cancelConsoleIO = windows.NewLazySystemDLL("kernel32.dll").NewProc("CancelSynchronousIo")

func newChatInput() (io.ReadCloser, func(), error) {
	var mode uint32
	if _, ok := readline.Stdin.(*readline.RawReader); !ok || windows.GetConsoleMode(windows.Handle(readline.GetStdin()), &mode) != nil {
		reader := readline.NewCancelableStdin(readline.Stdin)
		return reader, func() { _ = reader.Close() }, nil
	}
	if err := cancelConsoleIO.Find(); err != nil {
		return nil, nil, err
	}

	native := &windowsConsoleReader{raw: readline.NewRawReader()}
	reader := &windowsConsoleInput{
		CancelableStdin: readline.NewCancelableStdin(native),
		native:          native,
	}
	return reader, func() { _ = reader.Close() }, nil
}

// Keep readline's input-event decoding, but cancel the actual synchronous
// console read before waking its outer reader. The outer reader also lets
// shutdown restore the console if an unexpected OS cancellation error occurs.
type windowsConsoleInput struct {
	*readline.CancelableStdin
	native    *windowsConsoleReader
	closeOnce sync.Once
	closeErr  error
}

func (i *windowsConsoleInput) Close() error {
	i.closeOnce.Do(func() {
		i.closeErr = errors.Join(i.native.cancel(), i.CancelableStdin.Close())
	})
	return i.closeErr
}

type windowsConsoleReader struct {
	raw    *readline.RawReader
	mu     sync.Mutex
	closed bool
	thread windows.Handle
	done   chan struct{}
}

// CancelSynchronousIo targets a thread, not a file. Pin the read to its OS
// thread and never publish a handle beyond the lifetime of that read.
func (r *windowsConsoleReader) Read(p []byte) (int, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return 0, io.EOF
	}
	thread, err := windows.OpenThread(windows.THREAD_TERMINATE, false, windows.GetCurrentThreadId())
	if err != nil {
		r.mu.Unlock()
		return 0, err
	}
	r.thread = thread
	r.done = make(chan struct{})
	r.mu.Unlock()

	// Do not let a late OS read modify the caller's buffer after the outer
	// reader has returned on a cancellation failure.
	buf := make([]byte, len(p))
	n, err := r.raw.Read(buf)

	r.mu.Lock()
	defer r.mu.Unlock()
	_ = windows.CloseHandle(thread)
	r.thread = 0
	close(r.done)
	if r.closed {
		return 0, io.EOF
	}
	return copy(p, buf[:n]), err
}

func (r *windowsConsoleReader) cancel() error {
	r.mu.Lock()
	r.closed = true
	if r.thread == 0 {
		r.mu.Unlock()
		return nil
	}
	done := r.done
	r.mu.Unlock()

	// A cancellation can race with entry into ReadConsoleInputW, or with
	// readline skipping a non-key event and starting another native read.
	// Retry until the worker acknowledges completion, not just one request.
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	timeout := time.NewTimer(3 * time.Second)
	defer timeout.Stop()
	for {
		r.mu.Lock()
		if r.thread == 0 {
			r.mu.Unlock()
			return nil
		}
		ret, _, err := cancelConsoleIO.Call(uintptr(r.thread))
		r.mu.Unlock()
		if ret == 0 && !errors.Is(err, windows.ERROR_NOT_FOUND) {
			return fmt.Errorf("cancel Windows console input: %w", err)
		}
		select {
		case <-done:
			return nil
		case <-ticker.C:
		case <-timeout.C:
			return errors.New("timed out canceling Windows console input")
		}
	}
}
