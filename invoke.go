package sealeye

import (
	"context"
	"io"
	"slices"
)

// Outcome is how one run ended.
type Outcome struct {
	Code  int   // the exit code
	Value any   // the command's result, or nil if it failed
	Err   error // the error, if any; it has already been printed
}

// Invoke runs a command line and writes its result or error. It doesn't touch
// the process: everything it uses is in inv.
func (a *App) Invoke(ctx context.Context, inv Invocation) Outcome {
	return a.newSession(inv).invoke(ctx)
}

func (s *session) invoke(ctx context.Context) Outcome {
	streams := s.newIO()

	if args := s.inv.Args; len(args) > 0 && args[0] == completeCommand && s.app.builtins().Completion != "" {
		err := s.answerShell(ctx, streams, args[1:])

		return Outcome{Code: s.report(ctx, streams, err), Err: err}
	}

	s.parse()

	var page func(io.Writer) error

	switch {
	case s.globals.help:
		page = s.writeHelp
	case s.wantsVersion():
		page = s.writeVersion
	case s.wantsHelp():
		page = s.writeHelp
	}

	if page != nil {
		err := page(streams.Out)

		return Outcome{Code: s.report(ctx, streams, err), Err: err}
	}

	value, err := s.execute(ctx, streams)

	if !hasResult(err) {
		return Outcome{Code: s.report(ctx, streams, err), Err: err}
	}

	writeErr := s.writeResult(streams, value)
	if writeErr == nil {
		writeErr = streams.output.failure()
	}

	if writeErr != nil {
		return Outcome{Code: s.report(ctx, streams, writeErr), Value: value, Err: writeErr}
	}

	return Outcome{Code: s.report(ctx, streams, err), Value: value, Err: err}
}

// execute resolves the input and runs the command. The value is nil if the
// command didn't run.
func (s *session) execute(ctx context.Context, streams *IO) (any, error) {
	if _, err := s.resolve(); err != nil {
		return nil, err
	}

	for _, warning := range slices.Concat(s.deprecated, s.flagWarnings()) {
		streams.Warn("%s", warning)
	}

	var value any

	run := func(ctx context.Context) error {
		var err error

		value, err = s.call.run(ctx, streams)

		return err
	}

	if s.app.Around != nil && !s.info.builtin {
		err := s.app.Around(ctx, streams, run)

		return value, err
	}

	err := run(ctx)

	return value, err
}
