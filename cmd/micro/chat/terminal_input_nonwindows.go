//go:build !windows

package chat

import (
	"io"
	"os"
	"runtime"

	"github.com/chzyer/readline"
	"github.com/muesli/cancelreader"
)

func newChatInput() (io.ReadCloser, func(), error) {
	// Use a pollable reader where available so cancellation does not leave
	// a goroutine blocked on stdin. Preserve the fallback on other platforms.
	switch runtime.GOOS {
	case "linux", "darwin", "freebsd", "netbsd", "openbsd", "dragonfly":
		if f, ok := readline.Stdin.(*os.File); ok {
			if reader, err := cancelreader.NewReader(f); err == nil {
				return reader, func() { reader.Cancel() }, nil
			}
		}
	}
	reader := readline.NewCancelableStdin(readline.Stdin)
	return reader, func() { _ = reader.Close() }, nil
}
