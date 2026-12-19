package sealeye

import (
	"errors"
	"fmt"
	"strings"
)

// UsageError means the command line was wrong. Its problems are printed with
// the command's usage line, and the exit code is 2.
type UsageError struct {
	Problems []string
}

func (e *UsageError) Error() string { return strings.Join(e.Problems, "; ") }

// Usagef returns a [UsageError] with one problem. Return it from a handler to
// report a mistake in the input that only the handler can see.
func Usagef(format string, args ...any) error {
	return &UsageError{Problems: []string{fmt.Sprintf(format, args...)}}
}

// codeError is an error with its own exit code.
type codeError struct {
	code int
	err  error
}

func (e *codeError) Error() string { return e.err.Error() }
func (e *codeError) Unwrap() error { return e.err }

// WithCode returns err with the exit code the program should end with. It
// returns nil if err is nil.
func WithCode(code int, err error) error {
	if err == nil {
		return nil
	}

	return &codeError{code: code, err: err}
}

// exitError ends the program with a code but isn't a failure to report.
type exitError struct{ code int }

func (e *exitError) Error() string { return fmt.Sprintf("exit code %d", e.code) }

// Exit returns an error that sets the exit code and nothing else. The result is
// still printed, and no message is. Use it when the result itself says what
// went wrong, such as a list of failed tests.
func Exit(code int) error { return &exitError{code: code} }

// keepError is a failure whose result is still worth printing.
type keepError struct{ err error }

func (e *keepError) Error() string { return e.err.Error() }
func (e *keepError) Unwrap() error { return e.err }

// KeepResult returns an error that is reported as usual, but with the result
// printed too. Use it when part of the work succeeded. It returns nil if err is
// nil.
func KeepResult(err error) error {
	if err == nil {
		return nil
	}

	return &keepError{err: err}
}

// hasResult reports whether the result that came with err should be printed.
func hasResult(err error) bool {
	_, exit := errors.AsType[*exitError](err)
	_, keep := errors.AsType[*keepError](err)

	return err == nil || exit || keep
}
