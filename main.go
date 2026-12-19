package sealeye

import (
	"cmp"
	"context"
	"fmt"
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

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	signals := make(chan os.Signal, signalBuffer)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-signals
		cancel()
		<-signals
		os.Exit(codeInterrupted)
	}()

	return a.Invoke(ctx, Invocation{
		Args: os.Args[1:], Env: environment(os.Environ()),
		Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr,
		StdinTTY: isTerminal(os.Stdin), StdoutTTY: isTerminal(os.Stdout), StderrTTY: isTerminal(os.Stderr),
	}).Code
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
