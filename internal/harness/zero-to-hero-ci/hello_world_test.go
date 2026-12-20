package zerotoheroci

import (
	"os"
	"path/filepath"
	"testing"
)

// A nested module silently excludes this example from root go test ./....
func TestHelloWorldUsesRootModule(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "examples", "hello-world")
	if _, err := os.Stat(filepath.Join(dir, "main.go")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"go.mod", "go.sum"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("hello-world must use the root v6 module: %s stat error = %v", name, err)
		}
	}
}
