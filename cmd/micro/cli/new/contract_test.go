package new

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"github.com/urfave/cli/v2"
)

// TestZeroToOneContract locks the documented getting-started path:
// `micro new helloworld` must produce an ordinary Go service that the Go
// toolchain can build, run long enough to start, and call through its generated
// handler. The generated module is pointed back at this checkout so the
// contract stays local and deterministic in CI.
//
// It shells out to `micro new` (which runs `go mod tidy`) and `go build`, so
// it needs the Go toolchain and module access; it is skipped under `-short`.
func TestZeroToOneContract(t *testing.T) {
	generated := generateService(t, "helloworld")

	for _, rel := range []string{"go.mod", "main.go", "handler/helloworld.go", "README.md", "Makefile"} {
		if _, err := os.Stat(filepath.Join(generated.dir, rel)); err != nil {
			t.Fatalf("generated file %s: %v", rel, err)
		}
	}

	generated.assertLocalModule(t)
	generated.build(t)
	generated.run(t)
	generated.call(t, "Alice", "Hello Alice")
}

// TestZeroToOneNoMCPContract keeps the MCP opt-out path honest. Some services
// intentionally run without the local MCP listener, but that variant must still
// satisfy the same 0→1 contract: scaffold, tidy, and build without additional
// toolchain dependencies.
func TestZeroToOneNoMCPContract(t *testing.T) {
	generated := generateService(t, "worker", "--no-mcp")

	main, err := os.ReadFile(filepath.Join(generated.dir, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(main), "gateway/mcp") || strings.Contains(string(main), "WithMCP") {
		t.Fatalf("--no-mcp generated main.go with MCP wiring:\n%s", main)
	}

	generated.assertLocalModule(t)
	generated.build(t)
	generated.run(t)
	generated.call(t, "Bob", "Hello Bob")
}

func TestMicroVersionFromBuildInfo(t *testing.T) {
	const module = "go-micro.dev/v6"
	for _, tc := range []struct {
		name string
		main debug.Module
		deps []*debug.Module
		want string
	}{
		{"release archive", debug.Module{Path: module, Version: "v6.18.0+dirty"}, nil, "v6.18.0"},
		{"clean release", debug.Module{Path: module, Version: "v6.18.0"}, nil, "v6.18.0"},
		{"prerelease", debug.Module{Path: module, Version: "v6.19.0-rc.1+dirty"}, nil, "v6.19.0-rc.1"},
		{"pseudo-version", debug.Module{Path: module, Version: "v6.18.1-0.20261216190000-0123456789ab+dirty"}, nil, "v6.18.1-0.20261216190000-0123456789ab"},
		{"dependency", debug.Module{Path: "example.com/cli", Version: "v1.0.0"}, []*debug.Module{{Path: module, Version: "v6.18.0+dirty"}}, "v6.18.0"},
		{"development", debug.Module{Path: module, Version: "(devel)"}, nil, "latest"},
		{"unrelated module", debug.Module{Path: "example.com/cli", Version: "v1.0.0"}, nil, "latest"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info := &debug.BuildInfo{Main: tc.main, Deps: tc.deps}
			if got := microVersionFromBuildInfo(info); got != tc.want {
				t.Fatalf("module version = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPrintNextSteps(t *testing.T) {
	for _, noMCP := range []bool{false, true} {
		var out bytes.Buffer
		printNextSteps(&out, "helloworld", noMCP)
		for _, want := range []string{"cd helloworld", "micro run", "micro call helloworld Helloworld.Call"} {
			if !strings.Contains(out.String(), want) {
				t.Fatalf("missing %q: %s", want, out.String())
			}
		}
		if strings.Contains(out.String(), "micro chat") {
			t.Fatal("service instructions should show call")
		}
		if strings.Contains(out.String(), "http://localhost:3001/mcp/tools") == noMCP {
			t.Fatal("incorrect MCP hint")
		}
	}
}

func TestProjectTypes(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
		bad  bool
	}{
		{[]string{"hello"}, "service", false},
		{[]string{"hello", "--type", "app"}, "app", false},
		{[]string{"--type", "agent", "hello"}, "agent", false},
		{[]string{"hello", "--type=agent"}, "agent", false},
		{[]string{"hello", "--agent"}, "agent", false},
		{[]string{"hello", "--type"}, "", true},
		{[]string{"hello", "--type=unknown"}, "", true},
		{[]string{"--agent", "hello", "--type=app"}, "", true},
		{[]string{"--type=agent", "hello", "--type=app"}, "", true},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			set := flag.NewFlagSet("new", flag.ContinueOnError)
			set.String("type", "", "")
			set.Bool("agent", false, "")
			if err := set.Parse(tc.args); err != nil {
				t.Fatal(err)
			}
			got, err := projectType(cli.NewContext(cli.NewApp(), set, nil))
			if (err != nil) != tc.bad || got != tc.want {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}

func TestAppScaffoldBuild(t *testing.T) {
	generated := generateService(t, "helloapp", "--type=app")
	generated.assertLocalModule(t)
	generated.build(t)
}

func TestAgentTypeBuild(t *testing.T) {
	generated := generateService(t, "assistant", "--type=agent")
	generated.build(t)
}

func TestNewReturnsTidyError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script in place of go")
	}
	tmp := t.TempDir()
	t.Chdir(tmp)
	t.Setenv("GO111MODULE", "on")
	t.Setenv("MICRO_NEW_GO_MICRO_REPLACE", "")
	t.Setenv("PATH", tmp)
	if err := os.WriteFile(filepath.Join(tmp, "go"), []byte("#!/bin/sh\nexit 1\n"), 0755); err != nil {
		t.Fatal(err)
	}
	set := flag.NewFlagSet("micro-new", flag.ContinueOnError)
	if err := set.Parse([]string{"example"}); err != nil {
		t.Fatal(err)
	}
	err := Run(cli.NewContext(cli.NewApp(), set, nil))
	if err == nil || !strings.Contains(err.Error(), "go mod tidy:") {
		t.Fatalf("expected dependency error, got %v", err)
	}
}

func TestNewWithoutModules(t *testing.T) {
	tmp := t.TempDir()
	t.Chdir(tmp)
	t.Setenv("GO111MODULE", "off")
	t.Setenv("PATH", tmp) // No Go toolchain: module resolution must not run.
	t.Setenv("MICRO_NEW_GO_MICRO_REPLACE", filepath.Join(tmp, "missing"))
	set := flag.NewFlagSet("micro-new", flag.ContinueOnError)
	if err := set.Parse([]string{"example"}); err != nil {
		t.Fatal(err)
	}
	if err := Run(cli.NewContext(cli.NewApp(), set, nil)); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"go.mod", "go.sum"} {
		if _, err := os.Stat(filepath.Join(tmp, "example", name)); !os.IsNotExist(err) {
			t.Fatalf("unexpected %s in GOPATH mode: %v", name, err)
		}
	}
}

type generatedService struct {
	dir      string
	repoRoot string
}

func generateService(t *testing.T, name string, args ...string) generatedService {
	t.Helper()

	if testing.Short() {
		t.Skip("contract test shells out to the Go toolchain; skipped with -short")
	}

	repoRoot, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MICRO_NEW_GO_MICRO_REPLACE", repoRoot)

	tmp := t.TempDir()
	oldwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldwd)

	set := flag.NewFlagSet("micro-new", flag.ContinueOnError)
	set.String("type", "", "")
	set.Bool("no-mcp", false, "")
	set.Bool("proto", false, "")
	set.String("template", "", "")
	set.String("prompt", "", "")
	set.String("provider", "", "")
	set.String("api_key", "", "")
	if err := set.Parse(append(args, name)); err != nil {
		t.Fatal(err)
	}
	ctx := cli.NewContext(cli.NewApp(), set, nil)

	if err := Run(ctx); err != nil {
		t.Fatalf("micro new %s %s: %v", strings.Join(args, " "), name, err)
	}

	return generatedService{dir: filepath.Join(tmp, name), repoRoot: repoRoot}
}

func (g generatedService) assertLocalModule(t *testing.T) {
	t.Helper()

	modPath := filepath.Join(g.dir, "go.mod")
	mod, err := os.ReadFile(modPath)
	if err != nil {
		t.Fatal(err)
	}
	want := "replace go-micro.dev/v6 => " + filepath.ToSlash(g.repoRoot)
	if !strings.Contains(string(mod), want) {
		t.Fatalf("generated go.mod missing local replace %q:\n%s", want, mod)
	}
}

func (g generatedService) build(t *testing.T) {
	t.Helper()

	cmd := exec.Command("go", "build", "./...")
	cmd.Dir = g.dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("generated service go build ./... failed: %v\n%s", err, out)
	}
}

func (g generatedService) run(t *testing.T) {
	t.Helper()

	bin := filepath.Join(g.dir, "service-contract")
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Dir = g.dir
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("generated service go build -o service-contract . failed: %v\n%s", err, out)
	}

	cmd := exec.Command(bin)
	cmd.Dir = g.dir
	var out strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &out

	if err := cmd.Start(); err != nil {
		t.Fatalf("generated service failed to start: %v\n%s", err, out.String())
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case err := <-done:
		t.Fatalf("generated service exited early: %v\n%s", err, out.String())
	case <-time.After(2 * time.Second):
	}

	if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		t.Fatalf("failed to stop generated service: %v\n%s", err, out.String())
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatalf("generated service did not stop after kill\n%s", out.String())
	}
}

func (g generatedService) call(t *testing.T, name, want string) {
	t.Helper()

	testPath := filepath.Join(g.dir, "handler", "contract_test.go")
	testSrc := `package handler

import (
	"context"
	"testing"
)

func TestGeneratedCallContract(t *testing.T) {
	rsp := new(Response)
	if err := New().Call(context.Background(), &Request{Name: "` + name + `"}, rsp); err != nil {
		t.Fatal(err)
	}
	if rsp.Msg != "` + want + `" {
		t.Fatalf("Call response = %q, want %q", rsp.Msg, "` + want + `")
	}
}
`
	if err := os.WriteFile(testPath, []byte(testSrc), 0644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("go", "test", "./handler", "-run", "TestGeneratedCallContract", "-count=1")
	cmd.Dir = g.dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("generated service call contract failed: %v\n%s", err, out)
	}
}

func TestAgentScaffold(t *testing.T) {
	for _, args := range [][]string{{"--agent", "weather"}, {"weather", "--agent"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			t.Chdir(t.TempDir())
			t.Setenv("GO111MODULE", "off")
			set := flag.NewFlagSet("new", flag.ContinueOnError)
			set.Bool("agent", false, "")
			if err := set.Parse(args); err != nil {
				t.Fatal(err)
			}
			if err := Run(cli.NewContext(cli.NewApp(), set, nil)); err != nil {
				t.Fatal(err)
			}
			main, err := os.ReadFile("weather/main.go")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(main), `service.Handle(micro.NewAgent("weather"))`) || strings.Contains(string(main), "WithMCP") {
				t.Fatalf("unexpected scaffold:\n%s", main)
			}
			readme, err := os.ReadFile("weather/README.md")
			if err != nil || !strings.Contains(string(readme), "micro chat weather") {
				t.Fatalf("README: %s %v", readme, err)
			}
		})
	}
}

func TestAgentRejectsIncompatibleScaffold(t *testing.T) {
	for _, extra := range []string{"--proto", "--template=crud", "--prompt=weather"} {
		t.Run(extra, func(t *testing.T) {
			set := flag.NewFlagSet("new", flag.ContinueOnError)
			set.Bool("agent", false, "")
			set.Bool("proto", false, "")
			set.String("template", "", "")
			set.String("prompt", "", "")
			if err := set.Parse([]string{"--agent", extra, "weather"}); err != nil {
				t.Fatal(err)
			}
			if err := Run(cli.NewContext(cli.NewApp(), set, nil)); err == nil {
				t.Fatal("accepted incompatible scaffold")
			}
		})
	}
}
