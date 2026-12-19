package sealeyetest

import (
	"errors"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

// Result is how a run ended.
type Result struct {
	Stdout, Stderr string
	Code           int
	Value          any // what the command returned, or nil if it failed
	Err            error
}

// Parse reads a command line and returns the command's input, converted and
// validated, without running the command. In is the command's input type.
func Parse[In any](t testing.TB, app *sealeye.App, line string, opts ...Option) (In, error) {
	t.Helper()

	var zero In

	args, err := split(line)
	if err != nil {
		t.Fatalf("%q: %v", line, err)
	}

	s := newSettings(opts)
	s.checkConfig(t, app)

	value, err := app.Resolve(t.Context(), s.invocation(t, app.Config != nil, args, new(Output)))
	if err != nil {
		return zero, err
	}

	in, ok := value.(In)
	if !ok {
		t.Fatalf("%q fills a %T, not a %T", line, value, zero)
	}

	return in, nil
}

// Run runs a command line in memory, from parsing to the exit code.
func Run(t testing.TB, app *sealeye.App, line string, opts ...Option) Result {
	t.Helper()

	args, err := split(line)
	if err != nil {
		t.Fatalf("%q: %v", line, err)
	}

	var out Output

	s := newSettings(opts)
	s.checkConfig(t, app)

	if s.marked {
		app = withMarks(app)
	}

	outcome := app.Invoke(t.Context(), s.invocation(t, app.Config != nil, args, &out))
	s.checkAnswers(t)

	return Result{
		Stdout: showMarks(out.Stdout.String()), Stderr: out.Stderr.String(),
		Code: outcome.Code, Value: outcome.Value, Err: outcome.Err,
	}
}

// IO returns an IO for calling a handler directly, and what it wrote.
func IO(t testing.TB, opts ...Option) (*sealeye.IO, *Output) {
	t.Helper()

	out, s := new(Output), newSettings(opts)
	t.Cleanup(func() { s.checkAnswers(t) })

	return sealeye.NewIO(s.invocation(t, false, nil, out)), out
}

// Quote makes arg a single argument in a command line for [Parse] or [Run]. Use
// it for paths, such as those from t.TempDir.
func Quote(arg string) string {
	if arg != "" && !strings.ContainsAny(arg, " \t\n'\"") {
		return arg
	}

	return "'" + strings.ReplaceAll(arg, "'", `'"'"'`) + "'"
}

// split breaks a line into arguments at spaces. Single and double quotes keep
// text together; nothing else is special.
func split(line string) ([]string, error) {
	var (
		args   []string
		arg    strings.Builder
		inside bool // an argument has started
		quote  rune
	)

	for _, r := range line {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				arg.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, inside = r, true
		case strings.ContainsRune(" \t\n", r):
			if inside {
				args = append(args, arg.String())
				arg.Reset()

				inside = false
			}
		default:
			arg.WriteRune(r)

			inside = true
		}
	}

	if quote != 0 {
		return nil, errors.New("a quote is not closed")
	}

	if inside {
		args = append(args, arg.String())
	}

	return args, nil
}
