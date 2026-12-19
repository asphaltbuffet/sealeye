package sealeye

import (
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
