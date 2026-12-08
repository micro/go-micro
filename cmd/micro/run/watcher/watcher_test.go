package watcher

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWebAssetChangesTriggerRebuild(t *testing.T) {
	for _, name := range []string{"main.go", "index.html", "style.css", "app.js", "icon.svg"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, name)
			if err := os.WriteFile(file, []byte("before"), 0600); err != nil {
				t.Fatal(err)
			}
			w := New([]string{dir})
			w.scan(false)
			later := time.Now().Add(time.Second)
			if err := os.Chtimes(file, later, later); err != nil {
				t.Fatal(err)
			}
			got := w.scan(true)
			if len(got) != 1 || got[0] != dir {
				t.Fatalf("changed directories: %v", got)
			}
			if got := w.scan(true); len(got) != 0 {
				t.Fatalf("unchanged asset triggered rebuild: %v", got)
			}
		})
	}
}
