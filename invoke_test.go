package sealeye_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"strconv"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

type ran struct {
	sealeye.Outcome

	stdout, stderr string
}

func invoke(t *testing.T, app *sealeye.App, inv sealeye.Invocation) ran {
	t.Helper()

	for _, err := range app.Check() {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer

	inv.Stdout, inv.Stderr = &stdout, &stderr
	outcome := app.Invoke(t.Context(), inv)

	return ran{Outcome: outcome, stdout: stdout.String(), stderr: stderr.String()}
}

func (r ran) want(t *testing.T, code int, stdout, stderr string) {
	t.Helper()

	if r.Code != code {
		t.Errorf("code %d, want %d", r.Code, code)
	}

	if r.stdout != stdout {
		t.Errorf("stdout\n%q, want\n%q", r.stdout, stdout)
	}

	if r.stderr != stderr {
		t.Errorf("stderr\n%q, want\n%q", r.stderr, stderr)
	}
}

// handlerApp returns an app whose only command is "demo do", run by fn.
func handlerApp[Out any](fn func(context.Context, *sealeye.IO) (Out, error)) *sealeye.App {
	return &sealeye.App{Name: "demo", EnvPrefix: "DEMO", Commands: sealeye.Commands{
		&sealeye.Command[sealeye.None, Out]{Name: "do", Run: func(
			ctx context.Context, io *sealeye.IO, _ sealeye.None,
		) (Out, error) {
			return fn(ctx, io)
		}},
	}}
}

func TestExitCodes(t *testing.T) {
	t.Parallel()

	boom := errors.New("boom")

	tests := map[string]struct {
		err            error
		code           int
		stdout, stderr string
	}{
		"success":      {nil, 0, "result\n", ""},
		"error":        {boom, 1, "", "demo: boom\n"},
		"with code":    {sealeye.WithCode(4, boom), 4, "", "demo: boom\n"},
		"wrapped code": {fmt.Errorf("x: %w", sealeye.WithCode(4, boom)), 4, "", "demo: x: boom\n"},
		"exit":         {sealeye.Exit(1), 1, "result\n", ""},
		"wrapped exit": {fmt.Errorf("x: %w", sealeye.Exit(3)), 3, "result\n", ""},
		"own cancel":   {context.Canceled, 1, "", "demo: context canceled\n"},
		"code on usage": {
			sealeye.WithCode(5, sealeye.Usagef("no")),
			5,
			"",
			"demo do: no\nUsage: demo do [flags]\nRun 'demo do --help' for more.\n",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			app := handlerApp(func(context.Context, *sealeye.IO) (string, error) { return "result", tt.err })

			got := invoke(t, app, args("do"))
			got.want(t, tt.code, tt.stdout, tt.stderr)

			if !errors.Is(got.Err, tt.err) {
				t.Errorf("Err is %v", got.Err)
			}

			if (got.Value != nil) != (tt.stdout != "") {
				t.Errorf("Value is %v", got.Value)
			}
		})
	}

	if sealeye.WithCode(4, nil) != nil {
		t.Error("WithCode(4, nil) should be nil")
	}
}

func TestInterrupted(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	app := handlerApp(func(ctx context.Context, _ *sealeye.IO) (string, error) {
		cancel()

		return "partial", fmt.Errorf("fetching: %w", ctx.Err())
	})

	var out bytes.Buffer

	got := app.Invoke(ctx, sealeye.Invocation{Args: []string{"do"}, Stdout: &out, Stderr: &out})
	if got.Code != 130 || out.Len() != 0 {
		t.Errorf("code %d, output %q", got.Code, &out)
	}
}

func TestUsageErrorsLookTheSame(t *testing.T) {
	t.Parallel()

	const want = `demo add aoc: <day> 26 must be between 1 and 25
Usage: demo add aoc (<url> | <year> <day>) [flags]
Run 'demo add aoc --help' for more.
`

	invoke(t, newTestApp(), args("add aoc 2015 26")).want(t, 2, "", want)

	cmd := newAoC()
	cmd.Run = func(context.Context, *sealeye.IO, aocInput) (addResult, error) {
		return addResult{}, sealeye.Usagef("<day> 26 must be between 1 and 25")
	}
	app := appOf(&sealeye.Group{Name: "add", Commands: sealeye.Commands{cmd}})
	invoke(t, app, args("add aoc u")).want(t, 2, "", want)
}

func TestUsageLines(t *testing.T) {
	t.Parallel()

	tests := []struct {
		app  *sealeye.App
		line string
		want string
	}{
		{newTestApp(), "nope", "demo <command> [flags]"},
		{newTestApp(), "add nope", "demo add <command> [flags]"},
		{oneCommand(func(b *sealeye.Binder, in *values) {
			b.Form(sealeye.Arg(&in.A, "a"), sealeye.Args(&in.List, "more").Optional())
		}), "do --nope", "demo do <a> [<more>...] [flags]"},
		{oneCommand(func(b *sealeye.Binder, in *values) {
			b.Form()
			b.Form(sealeye.Arg(&in.A, "a"), sealeye.Arg(&in.B, "b"))
		}), "do --nope", "demo do [<a> <b>] [flags]"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()

			got := invoke(t, tt.app, args(tt.line))
			if got.Code != 2 || !strings.Contains(got.stderr, "\nUsage: "+tt.want+"\n") {
				t.Errorf("code %d\n%s", got.Code, got.stderr)
			}
		})
	}
}

func TestEveryProblemHasItsOwnLine(t *testing.T) {
	t.Parallel()

	got := invoke(t, newTestApp(), args("add aoc 2014 26"))
	if want := "demo add aoc: <year> 2014 must be at least 2015\ndemo add aoc: <day> 26"; !strings.HasPrefix(
		got.stderr,
		want,
	) {
		t.Errorf("got %s", got.stderr)
	}
}

func noisyApp(err error) *sealeye.App {
	return handlerApp(func(_ context.Context, io *sealeye.IO) (addResult, error) {
		io.Status("working on %d", 1)
		io.Warn("careful: %s", "hot")

		return addResult{Title: "a<b"}, err
	})
}

func TestQuietAndJSON(t *testing.T) {
	t.Parallel()

	const (
		status   = "working on 1\n"
		warning  = "warning: careful: hot\n"
		text     = "added a<b\n"
		jsonText = "{\n  \"title\": \"a<b\"\n}\n"
	)

	levels := map[string]struct {
		flags string
		env   map[string]string
		level int
	}{
		"normal":        {"", nil, 0},
		"-q":            {"-q", nil, 1},
		"-qq":           {"-qq", nil, 2},
		"twice":         {"--quiet --quiet", nil, 2},
		"number":        {"--quiet=2", nil, 2},
		"three":         {"-qqq", nil, 2},
		"env 2":         {"", map[string]string{"DEMO_QUIET": "2"}, 2},
		"env true":      {"", map[string]string{"DEMO_QUIET": "true"}, 1},
		"env false":     {"", map[string]string{"DEMO_QUIET": "false"}, 0},
		"flag over env": {"-q", map[string]string{"DEMO_QUIET": "2"}, 1},
	}

	for name, level := range levels {
		for _, mode := range []string{"text", "--json", "DEMO_JSON"} {
			t.Run(name+" "+mode, func(t *testing.T) {
				t.Parallel()

				inv := args("do " + level.flags)
				inv.Env = map[string]string{}
				maps.Copy(inv.Env, level.env)

				switch mode {
				case "--json":
					inv.Args = append(inv.Args, "--json")
				case "DEMO_JSON":
					inv.Env["DEMO_JSON"] = "1"
				}

				stdout, stderr := text, ""
				if mode == "text" && level.level == 0 {
					stderr += status
				}

				if level.level < 2 {
					stderr += warning
				} else {
					stdout = ""
				}

				if mode != "text" {
					stdout = jsonText
				}

				invoke(t, noisyApp(nil), inv).want(t, 0, stdout, stderr)

				// An error is always shown.
				failure := "demo: boom\n"
				if mode != "text" {
					failure = `{"error":{"code":1,"message":"boom"}}` + "\n"
				}

				invoke(t, noisyApp(errors.New("boom")), inv).want(t, 1, "", stderr+failure)
			})
		}
	}
}

func TestBadQuietVariable(t *testing.T) {
	t.Parallel()

	inv := args("do")
	inv.Env = map[string]string{"DEMO_QUIET": "loud"}

	got := invoke(t, noisyApp(nil), inv)
	if got.Code != 2 ||
		!strings.Contains(got.stderr, `--quiet "loud" (from DEMO_QUIET) must be 0, 1, 2, true or false`) {
		t.Errorf("code %d\n%s", got.Code, got.stderr)
	}
}

func TestUsageErrorAsJSON(t *testing.T) {
	t.Parallel()

	const want = `{"error":{"code":2,"message":"<day> 26 must be between 1 and 25",` +
		`"problems":["<day> 26 must be between 1 and 25"]}}` + "\n"

	invoke(t, newTestApp(), args("add aoc 2015 26 --json")).want(t, 2, "", want)
}

func TestNoneHasNoJSON(t *testing.T) {
	t.Parallel()

	app := handlerApp(func(_ context.Context, io *sealeye.IO) (sealeye.None, error) {
		if io.JSON() {
			return sealeye.None{}, errors.New("JSON should be off")
		}

		_, err := fmt.Fprint(io.Out, "raw")

		return sealeye.None{}, err
	})

	got := invoke(t, app, args("do --json"))
	if got.Code != 2 || !strings.Contains(got.stderr, "this command has no JSON output") {
		t.Errorf("code %d\n%s", got.Code, got.stderr)
	}

	inv := args("do -qq")
	inv.Env = map[string]string{"DEMO_JSON": "1"}
	invoke(t, app, inv).want(t, 0, "raw", "")
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestWriteFailureIsReported(t *testing.T) {
	t.Parallel()

	for _, err := range []error{nil, sealeye.Exit(3)} {
		app := handlerApp(func(context.Context, *sealeye.IO) (string, error) { return "result", err })

		var stderr bytes.Buffer

		got := app.Invoke(t.Context(), sealeye.Invocation{
			Args: []string{"do"}, Stdout: brokenWriter{}, Stderr: &stderr,
		})
		if got.Code != 1 || stderr.String() != "demo: writing output: disk full\n" {
			t.Errorf("code %d, stderr %q", got.Code, &stderr)
		}
	}
}

type pointerResult struct{}

func (*pointerResult) WriteText(w io.Writer) error {
	_, err := io.WriteString(w, "pointer\n")

	return err
}

func TestResultShapes(t *testing.T) {
	t.Parallel()

	byValue := handlerApp(func(context.Context, *sealeye.IO) (pointerResult, error) { return pointerResult{}, nil })
	invoke(t, byValue, args("do")).want(t, 0, "pointer\n", "")

	missing := handlerApp(func(context.Context, *sealeye.IO) (*pointerResult, error) { return nil, sealeye.Exit(1) })
	invoke(t, missing, args("do")).want(t, 1, "", "")

	empty := handlerApp(func(context.Context, *sealeye.IO) (string, error) { return "", nil })
	invoke(t, empty, args("do")).want(t, 0, "", "")
}

func TestAround(t *testing.T) {
	t.Parallel()

	var log []string

	app := noisyApp(nil)
	app.Around = func(ctx context.Context, _ *sealeye.IO, next func(context.Context) error) error {
		log = append(log, "before")
		err := next(ctx)
		log = append(log, "after")

		return err
	}

	invoke(t, app, args("do -q")).want(t, 0, "added a<b\n", "warning: careful: hot\n")
	invoke(t, app, args("do extra"))

	if got := strings.Join(log, " "); got != "before after" {
		t.Errorf("got %q", got)
	}

	app.Around = func(context.Context, *sealeye.IO, func(context.Context) error) error {
		return sealeye.WithCode(7, errors.New("locked"))
	}
	invoke(t, app, args("do")).want(t, 7, "", "demo: locked\n")

	app.Around = func(context.Context, *sealeye.IO, func(context.Context) error) error { return nil }
	invoke(t, app, args("do --json")).want(t, 0, "", "")
}

func TestOneAppRunsInParallel(t *testing.T) {
	t.Parallel()

	app := newTestApp()

	for day := 1; day <= 20; day++ {
		t.Run(strconv.Itoa(day), func(t *testing.T) {
			t.Parallel()

			want := fmt.Sprintf("added 2015 day %d\n", day)
			invoke(t, app, args(fmt.Sprintf("add aoc 2015 %d", day))).want(t, 0, want, "")
		})
	}
}

func TestDeprecatedCommandWarns(t *testing.T) {
	t.Parallel()

	cmd := newAoC()
	cmd.Name, cmd.Deprecated = "download", "use add aoc"

	invoke(t, appOf(cmd), args("download u")).
		want(t, 0, "added u\n", "warning: \"download\" is deprecated: use add aoc\n")
}

func TestIO(t *testing.T) {
	t.Parallel()

	source := mapSource{"a": {"b"}}
	streams := sealeye.NewIO(sealeye.Invocation{Env: map[string]string{"EMPTY": ""}, Source: source})

	if v, ok := streams.Getenv("EMPTY"); v != "" || !ok {
		t.Errorf("EMPTY: %q %v", v, ok)
	}

	if got, err := streams.Source(); err != nil || got == nil {
		t.Errorf("source: %v %v", got, err)
	}

	if streams.Quiet() != 0 || streams.JSON() || streams.Plain() || streams.Interactive() {
		t.Error("a zero invocation should be loud, plain text and not interactive")
	}

	// Missing streams must not crash a handler.
	streams.Status("ignored")

	if b, err := io.ReadAll(streams.In); err != nil || len(b) != 0 {
		t.Errorf("stdin: %q %v", b, err)
	}

	if _, err := sealeye.NewIO(sealeye.Invocation{}).Source(); err == nil {
		t.Error("want an error when there is no config")
	}

	if !sealeye.NewIO(sealeye.Invocation{StdinTTY: true, StderrTTY: true}).Interactive() {
		t.Error("two terminals should be interactive")
	}

	app := handlerApp(func(_ context.Context, io *sealeye.IO) (string, error) {
		return fmt.Sprint(io.Quiet(), io.JSON(), io.Plain()), nil
	})
	invoke(t, app, args("do -q --plain")).want(t, 0, "1 false true\n", "")
}
