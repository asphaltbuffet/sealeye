package sealeye

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/term"
)

// signalBuffer holds the first signal, which cancels the run, and the second,
// which ends the program.
const signalBuffer = 2

// Main runs the app as a program and exits. It is the only part of this package
// that uses the process's arguments, environment, streams and signals.
//
// Ctrl+C cancels the context that commands receive. A second Ctrl+C ends the
// program at once.
func Main(a *App) {
	os.Exit(a.main())
}

func (a *App) main() int {
	if errs := a.Check(); len(errs) > 0 {
		fmt.Fprintf(os.Stderr, "%s: invalid definition:\n", cmp.Or(a.Name, filepath.Base(os.Args[0])))

		for _, err := range errs {
			fmt.Fprintf(os.Stderr, "  %v\n", err)
		}

		return codeFailure
	}

	// A program that can't tell where it is can still use absolute paths.
	dir, _ := os.Getwd()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	signals := make(chan os.Signal, signalBuffer)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)

	s := a.newSession(Invocation{
		Args: os.Args[1:], Env: environment(os.Environ()),
		Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr,
		StdinTTY: isTerminal(os.Stdin), StdoutTTY: isTerminal(os.Stdout), StderrTTY: isTerminal(os.Stderr),
		Size:  terminalSize(os.Stderr, os.Stdout),
		Files: diskFiles{}, Dir: dir,
	})

	go func() {
		<-signals
		cancel()
		<-signals
		s.display.abandon()
		os.Exit(codeInterrupted)
	}()

	return s.invoke(ctx).Code
}

// terminalSize returns a function that measures the first file that is a
// terminal. It returns nil if a terminal can't do more than plain text.
func terminalSize(files ...*os.File) func() (int, int) {
	for _, file := range files {
		if isTerminal(file) && !enableEscapes(int(file.Fd())) {
			return nil
		}
	}

	return func() (int, int) {
		for _, file := range files {
			if width, height, err := term.GetSize(int(file.Fd())); err == nil {
				return width, height
			}
		}

		return 0, 0
	}
}

func environment(entries []string) map[string]string {
	env := make(map[string]string, len(entries))

	for _, entry := range entries {
		if name, value, ok := strings.Cut(entry, "="); ok {
			env[name] = value
		}
	}

	return env
}

func isTerminal(file *os.File) bool { return term.IsTerminal(int(file.Fd())) }

// diskFiles is [Files] on the real disk.
type diskFiles struct{}

func (diskFiles) Open(path string) (fs.File, error) { return os.Open(path) }

func (diskFiles) Create(path string, perm fs.FileMode) (io.WriteCloser, error) {
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
}

func (diskFiles) Stat(path string) (fs.FileInfo, error) { return os.Stat(path) }

func (diskFiles) Remove(path string) error { return os.Remove(path) }

func (diskFiles) MkdirAll(path string, perm fs.FileMode) error { return os.MkdirAll(path, perm) }
