package sealeye_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

var mainAppDir string // set by TestMain

var (
	buildMainApp     = sync.OnceValues(func() (string, error) { return buildApp("mainapp") })
	buildCompleteApp = sync.OnceValues(func() (string, error) { return buildApp("completeapp") })
)

func buildApp(name string) (string, error) {
	binary := filepath.Join(mainAppDir, name)
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}

	out, err := exec.Command("go", "build", "-o", binary, "./testdata/"+name).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%w\n%s", err, out)
	}

	return binary, nil
}

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "sealeye")
	if err != nil {
		panic(err)
	}

	mainAppDir = dir
	code := m.Run()
	_ = os.RemoveAll(dir)

	os.Exit(code)
}

func mainApp(t *testing.T, env string, args ...string) (*exec.Cmd, *bytes.Buffer) {
	t.Helper()

	if testing.Short() {
		t.Skip("runs a program")
	}

	binary, err := buildMainApp()
	if err != nil {
		t.Fatal(err)
	}

	var stderr bytes.Buffer

	cmd := exec.CommandContext(t.Context(), binary, args...)
	cmd.Env = append(os.Environ(), env)
	cmd.Stderr = &stderr

	return cmd, &stderr
}

func exitCode(err error) int {
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return exit.ExitCode()
	}

	return 0
}

func TestMainExitCodes(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		code           int
		stdout, stderr string
	}{
		"ok":   {0, "/x=y interactive=false\n", ""},
		"fail": {1, "", "demo: boom\n"},
		"nope": {
			2,
			"",
			"demo: unknown command \"nope\" for \"demo\"\nUsage: demo <command> [flags]\nRun 'demo --help' for more.\n",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cmd, stderr := mainApp(t, "DEMO_HOME=/x=y", name)
			stdout, err := cmd.Output()

			if exitCode(err) != tt.code || string(stdout) != tt.stdout || stderr.String() != tt.stderr {
				t.Errorf("%v\nstdout %q\nstderr %q", err, stdout, stderr)
			}
		})
	}
}

func TestMainRejectsBrokenDefinition(t *testing.T) {
	t.Parallel()

	cmd, stderr := mainApp(t, "DEMO_BROKEN=1", "ok")
	stdout, err := cmd.Output()

	const want = "demo: invalid definition:\n" +
		"  demo: \"ok\" names both ok and ok\n" +
		"  demo: command has no name\n"

	if exitCode(err) != 1 || len(stdout) != 0 || stderr.String() != want {
		t.Errorf("%v\nstdout %q\nstderr %q", err, stdout, stderr)
	}
}

func TestMainInterrupted(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("Windows has no SIGINT to send")
	}

	for _, name := range []string{"wait", "child", "ignore"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cmd, stderr := mainApp(t, "", name)

			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}

			if err = cmd.Start(); err != nil {
				t.Fatal(err)
			}

			lines := bufio.NewScanner(stdout)
			lines.Scan() // ready

			interrupt(t, cmd)

			if name == "ignore" {
				lines.Scan() // ignoring
				interrupt(t, cmd)
			}

			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()

			stop := context.AfterFunc(ctx, func() { _ = cmd.Process.Kill() })
			defer stop()

			if err = cmd.Wait(); exitCode(err) != 130 || stderr.Len() != 0 {
				t.Errorf("%v\nstderr %q", err, stderr)
			}
		})
	}
}

func interrupt(t *testing.T, cmd *exec.Cmd) {
	t.Helper()

	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
}

func TestOnlyMainTouchesTheProcess(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}

	forbidden := []string{
		"Args", "Exit", "Stdin", "Stdout", "Stderr", "Getenv", "LookupEnv", "Environ",
		// The files and the working directory belong to Files and Invocation.Dir.
		"Open", "OpenFile", "Create", "ReadFile", "WriteFile", "Stat", "Lstat", "Remove", "RemoveAll",
		"Mkdir", "MkdirAll", "MkdirTemp", "CreateTemp", "ReadDir", "Rename", "Getwd", "Chdir",
	}

	for _, file := range files {
		if file == "main.go" || strings.HasSuffix(file, "_test.go") {
			continue
		}

		tree, parseErr := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if parseErr != nil {
			t.Fatal(parseErr)
		}

		for _, spec := range tree.Imports {
			if spec.Path.Value == `"os/signal"` {
				t.Errorf("%s imports os/signal", file)
			}
		}

		ast.Inspect(tree, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if x, isIdent := sel.X.(*ast.Ident); isIdent && x.Name == "os" &&
					slices.Contains(forbidden, sel.Sel.Name) {
					t.Errorf("%s uses os.%s", file, sel.Sel.Name)
				}
			}

			return true
		})
	}
}

// needs returns the path of a program from the dev shell.
func needs(t *testing.T, name string) string {
	t.Helper()

	path, err := exec.LookPath(name)
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("%s is missing from the dev shell", name)
		}

		t.Skipf("%s isn't installed", name)
	}

	return path
}

func TestMainFilesUseTheDiskInTheWorkingDirectory(t *testing.T) {
	t.Parallel()

	cmd, stderr := mainApp(t, "", "files")
	cmd.Dir = t.TempDir()

	stdout, err := cmd.Output()
	if err != nil || string(stdout) != "out.txt 2\n" {
		t.Fatalf("%v\nstdout %q\nstderr %q", err, stdout, stderr)
	}

	out := filepath.Join(cmd.Dir, "sub", "dir", "out.txt")

	if text, readErr := os.ReadFile(out); readErr != nil || string(text) != "hi" {
		t.Errorf("out.txt: got %q, %v, want hi", text, readErr)
	}

	if info, statErr := os.Stat(out); statErr != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("out.txt: got %v, %v, want mode 0600", info, statErr)
	}

	if _, statErr := os.Stat(filepath.Join(cmd.Dir, "scratch.txt")); !errors.Is(statErr, fs.ErrNotExist) {
		t.Errorf("scratch.txt: got %v, want it removed", statErr)
	}
}
