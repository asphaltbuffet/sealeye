package sealeyetest_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/sealeyetest"
)

type addInput struct {
	Year, Day int
	Language  string
}

type added struct{ Title string }

func (a added) WriteText(w io.Writer) error {
	_, err := fmt.Fprintln(w, "added", a.Title)

	return err
}

type program struct {
	runs  atomic.Int32
	opens atomic.Int32
}

func (p *program) command() *sealeye.Command[addInput, added] {
	return &sealeye.Command[addInput, added]{
		Name: "add", Short: "add a puzzle", Examples: []string{"add 2015 1 --lang go"},
		Input: func(b *sealeye.Binder, in *addInput) {
			b.Form(sealeye.Arg(&in.Year, "year", sealeye.Min(2015)), sealeye.Arg(&in.Day, "day"))
			b.Flag(&in.Language, "lang", "l", "language").Env("DEMO_LANGUAGE").Config("language")
		},
		Run: func(_ context.Context, _ *sealeye.IO, in addInput) (added, error) {
			p.runs.Add(1)

			return added{Title: fmt.Sprintf("%d/%d %s", in.Year, in.Day, in.Language)}, nil
		},
	}
}

func (p *program) app(commands ...sealeye.CommandOrGroup) *sealeye.App {
	return &sealeye.App{
		Name: "demo", Short: "a demonstration", EnvPrefix: "DEMO",
		Commands: append(sealeye.Commands{p.command()}, commands...),
		Config: &sealeye.Config{
			Flag: "config-file", Short: "c", Help: "config file",
			Open: func(string, func(string) (string, bool)) (sealeye.Source, error) {
				p.opens.Add(1)

				return fileSource{}, nil
			},
		},
	}
}

type fileSource struct{}

func (fileSource) Lookup(string) (sealeye.Value, bool, error) {
	return sealeye.Value{Strings: []string{"from file"}, Origin: "demo.toml"}, true, nil
}

func newApp() *sealeye.App { return new(program).app() }

// recorder is a [testing.TB] that records failures instead of reporting them.
type recorder struct {
	testing.TB

	messages []string
	cleanups []func()
}

func (r *recorder) Helper()           {}
func (r *recorder) Cleanup(fn func()) { r.cleanups = append(r.cleanups, fn) }
func (r *recorder) Errorf(format string, args ...any) {
	r.messages = append(r.messages, fmt.Sprintf(format, args...))
}

func (r *recorder) Fatal(args ...any) {
	r.messages = append(r.messages, fmt.Sprint(args...))
	runtime.Goexit()
}

func (r *recorder) Fatalf(format string, args ...any) {
	r.Errorf(format, args...)
	runtime.Goexit()
}

// record runs fn as if it were a test and returns its failures.
func record(t *testing.T, fn func(t testing.TB)) []string {
	t.Helper()

	r := &recorder{TB: t}
	done := make(chan struct{})

	go func() {
		defer close(done)

		fn(r)
	}()

	<-done

	for _, cleanup := range r.cleanups {
		cleanup()
	}

	return r.messages
}

func wantFailure(t *testing.T, messages []string, parts ...string) {
	t.Helper()

	if len(messages) != 1 {
		t.Fatalf("got %d failures, want 1: %q", len(messages), messages)
	}

	for _, part := range parts {
		if !strings.Contains(messages[0], part) {
			t.Errorf("%q does not mention %q", messages[0], part)
		}
	}
}

func TestParse(t *testing.T) {
	t.Parallel()

	in, err := sealeyetest.Parse[addInput](t, newApp(), "add 2015 1", sealeyetest.Config("language", "py"))
	if want := (addInput{Year: 2015, Day: 1, Language: "py"}); err != nil || in != want {
		t.Errorf("got %+v, %v", in, err)
	}

	in, err = sealeyetest.Parse[addInput](t, newApp(), "add 2015 1",
		sealeyetest.Config("language", "py"), sealeyetest.Env("DEMO_LANGUAGE", "go"))
	if err != nil || in.Language != "go" {
		t.Errorf("got %+v, %v", in, err)
	}

	_, err = sealeyetest.Parse[addInput](t, newApp(), "add 2014 1 --lang "+sealeyetest.Quote("a b"))
	if err == nil || err.Error() != "<year> 2014 must be at least 2015" {
		t.Errorf("got %v", err)
	}

	_, err = sealeyetest.Parse[addInput](t, newApp(), "add 2015 x", sealeyetest.Config("language", "py"))
	if _, ok := errors.AsType[*sealeye.UsageError](err); !ok {
		t.Errorf("got %v", err)
	}
}

func TestParseMistakes(t *testing.T) {
	t.Parallel()

	wantFailure(t, record(t, func(t testing.TB) { sealeyetest.Parse[string](t, newApp(), "add 2015 1") }),
		"sealeyetest_test.addInput", "string")
	wantFailure(t, record(t, func(t testing.TB) { sealeyetest.Parse[addInput](t, newApp(), `add "2015 1`) }),
		"quote")
	wantFailure(t, record(t, func(t testing.TB) { sealeyetest.Run(t, newApp(), `add '2015 1`) }),
		"quote")
}

func TestRun(t *testing.T) {
	t.Parallel()

	got := sealeyetest.Run(t, newApp(), `add 2015 1 --lang "a 'b'"`)
	if got.Code != 0 || got.Stdout != "added 2015/1 a 'b'\n" || got.Stderr != "" || got.Err != nil {
		t.Errorf("got %+v", got)
	}

	if want := (added{Title: "2015/1 a 'b'"}); got.Value != want {
		t.Errorf("Value is %v", got.Value)
	}

	if got = sealeyetest.Run(t, newApp(), "nope"); got.Code != 2 || got.Err == nil || got.Stderr == "" {
		t.Errorf("got %+v", got)
	}
}

func TestQuoteRoundTrip(t *testing.T) {
	t.Parallel()

	app := &sealeye.App{Name: "demo", Root: &sealeye.Command[[]string, sealeye.None]{
		Input: func(b *sealeye.Binder, in *[]string) { b.Form(sealeye.Args(in, "arg").Optional()) },
		Run:   func(context.Context, *sealeye.IO, []string) (sealeye.None, error) { return sealeye.None{}, nil },
	}}

	for _, arg := range []string{"plain", "", "a b", "it's", `say "hi"`, `both ' and "`, "tab\there", "/tmp/my dir/o'brien"} {
		got, err := sealeyetest.Parse[[]string](t, app, "x "+sealeyetest.Quote(arg)+"  y")
		if err != nil || len(got) != 3 || got[1] != arg {
			t.Errorf("%q became %q, %v", arg, got, err)
		}
	}
}

func TestIsolation(t *testing.T) {
	t.Setenv("DEMO_LANGUAGE", "from the real environment")

	p := new(program)

	in, err := sealeyetest.Parse[addInput](t, p.app(), "add 2015 1")
	if err != nil || in.Language != "" || p.opens.Load() != 0 {
		t.Errorf("got %+v, %v, config opened %d times", in, err, p.opens.Load())
	}

	in, err = sealeyetest.Parse[addInput](t, p.app(), "add 2015 1", sealeyetest.UseConfig())
	if err != nil || in.Language != "from file" || p.opens.Load() != 1 {
		t.Errorf("UseConfig: got %+v, %v, config opened %d times", in, err, p.opens.Load())
	}

	in, err = sealeyetest.Parse[addInput](t, p.app(), "add 2015 1 -c x.toml")
	if err != nil || in.Language != "from file" || p.opens.Load() != 2 {
		t.Errorf("flag: got %+v, %v, config opened %d times", in, err, p.opens.Load())
	}
}

func askApp() *sealeye.App {
	return &sealeye.App{Name: "demo", Root: &sealeye.Command[sealeye.None, string]{
		Run: func(ctx context.Context, io *sealeye.IO, _ sealeye.None) (string, error) {
			name, err := io.Ask(ctx, "Name", "", "name")
			if err != nil {
				return "", err
			}

			sure, err := io.Confirm(ctx, "Sure?", "yes")

			return fmt.Sprint(name, " ", sure), err
		},
	}}
}

func TestAnswers(t *testing.T) {
	t.Parallel()

	got := sealeyetest.Run(t, askApp(), "", sealeyetest.Answer("Name", "ada"), sealeyetest.Answer("Sure?", "yes"))
	if got.Code != 0 || got.Stdout != "ada true\n" {
		t.Errorf("got %+v", got)
	}

	got = sealeyetest.Run(t, askApp(), "", sealeyetest.Terminal(), sealeyetest.Stdin("bob\nn\n"))
	if got.Stdout != "bob false\n" {
		t.Errorf("typed: got %+v", got)
	}

	if got = sealeyetest.Run(t, askApp(), "", sealeyetest.Stdin("bob\nn\n")); got.Code != 2 {
		t.Errorf("no terminal: got %+v", got)
	}

	wantFailure(t, record(t, func(t testing.TB) {
		sealeyetest.Run(t, askApp(), "", sealeyetest.Answer("Name", "ada"))
	}), `"Sure?"`)

	wantFailure(t, record(t, func(t testing.TB) {
		sealeyetest.Run(t, askApp(), "", sealeyetest.Answer("Name", "ada"),
			sealeyetest.Answer("Sure?", "no"), sealeyetest.Answer("Age", "36"))
	}), `"Age"`)
}

func TestIO(t *testing.T) {
	t.Parallel()

	streams, out := sealeyetest.IO(t,
		sealeyetest.Config("key", "a", "b"), sealeyetest.Env("X", "1"), sealeyetest.Answer("Name", "ada"))

	fmt.Fprint(streams.Out, "result")
	streams.Status("working")

	if out.Stdout.String() != "result" || out.Stderr.String() != "working\n" {
		t.Errorf("got %q and %q", &out.Stdout, &out.Stderr)
	}

	source, err := streams.Source()
	if err != nil {
		t.Fatal(err)
	}

	value, ok, _ := source.Lookup("key")
	if !ok || len(value.Strings) != 2 || value.Origin != "test config" {
		t.Errorf("got %+v, %v", value, ok)
	}

	if x, _ := streams.Getenv("X"); x != "1" {
		t.Errorf("X is %q", x)
	}

	if name, askErr := streams.Ask(t.Context(), "Name", "", ""); name != "ada" || askErr != nil {
		t.Errorf("got %q, %v", name, askErr)
	}

	wantFailure(t, record(t, func(t testing.TB) { sealeyetest.IO(t, sealeyetest.Answer("Unused", "x")) }), `"Unused"`)
}

func TestHandlersSeeMissingConfig(t *testing.T) {
	t.Parallel()

	app := &sealeye.App{Name: "demo", Root: &sealeye.Command[sealeye.None, string]{
		Run: func(_ context.Context, io *sealeye.IO, _ sealeye.None) (string, error) {
			_, err := io.Source()

			return "ok", err
		},
	}}

	if got := sealeyetest.Run(t, app, ""); got.Code != 1 {
		t.Errorf("an app without config should fail in a test as it does for real: %+v", got)
	}
}

func TestCheck(t *testing.T) {
	t.Parallel()

	p := new(program)

	sealeyetest.Check(t, func() *sealeye.App { return p.app() })

	changed := func(change func(*sealeye.Command[addInput, added])) sealeye.CommandOrGroup {
		cmd := p.command()
		cmd.Name = "other"
		change(cmd)

		return cmd
	}

	tests := map[string]struct {
		app  *sealeye.App
		want []string
	}{
		"definition": {
			p.app(changed(func(c *sealeye.Command[addInput, added]) { c.Run, c.Examples = nil, nil })),
			[]string{"demo other: Run is missing"},
		},
		"missing Short": {
			p.app(changed(func(c *sealeye.Command[addInput, added]) { c.Short, c.Examples = "", nil })),
			[]string{"demo other: missing Short"},
		},
		"bad example": {
			p.app(changed(func(c *sealeye.Command[addInput, added]) { c.Examples = []string{"other 1999 1"} })),
			[]string{"demo other", `"demo other 1999 1"`, "<year> 1999 must be at least 2015"},
		},
		"example with a lone quote": {
			p.app(changed(func(c *sealeye.Command[addInput, added]) { c.Examples = []string{`other "2015 1`} })),
			[]string{"demo other", "quote"},
		},
	}

	for name, tt := range tests {
		wantFailure(t, record(t, func(t testing.TB) {
			sealeyetest.Check(t, func() *sealeye.App { return tt.app })
		}), tt.want...)

		if t.Failed() {
			t.Fatal(name)
		}
	}

	hidden := p.app(
		changed(func(c *sealeye.Command[addInput, added]) { c.Short, c.Examples, c.Hidden = "", nil, true }),
	)
	sealeyetest.Check(t, func() *sealeye.App { return hidden })

	if p.runs.Load() != 0 || p.opens.Load() != 0 {
		t.Errorf("Check ran a command %d times and opened config %d times", p.runs.Load(), p.opens.Load())
	}
}

func TestCheckRendersHelp(t *testing.T) {
	t.Parallel()

	app := newApp()
	app.Help = func(_ io.Writer, d sealeye.HelpData) error {
		if d.Path == "demo add" {
			return errors.New("template is broken")
		}

		return nil
	}

	wantFailure(t, record(t, func(t testing.TB) { sealeyetest.Check(t, func() *sealeye.App { return app }) }),
		"demo add", "template is broken")
}

func TestConfigNeedsAnAppWithConfig(t *testing.T) {
	t.Parallel()

	app := askApp()

	wantFailure(t, record(t, func(t testing.TB) { sealeyetest.Run(t, app, "", sealeyetest.Config("language", "py")) }),
		"language", "no config")
	wantFailure(t, record(t, func(t testing.TB) {
		_, _ = sealeyetest.Parse[sealeye.None](t, app, "", sealeyetest.Config("language", "py"))
	}), "language", "no config")
}

type sinceInput struct{ Since time.Time }

func TestNowAndLocationFixTheClock(t *testing.T) {
	t.Parallel()

	loc := time.FixedZone("test", 3*60*60)
	now := time.Date(2026, 12, 18, 15, 30, 0, 0, loc)

	app := &sealeye.App{Name: "demo", Commands: sealeye.Commands{&sealeye.Command[sinceInput, string]{
		Name: "show", Short: "show",
		Input: func(b *sealeye.Binder, in *sinceInput) { b.Flag(&in.Since, "since", "", "start") },
		Run:   func(context.Context, *sealeye.IO, sinceInput) (string, error) { return "ok", nil },
	}}}

	opts := []sealeyetest.Option{sealeyetest.Now(now), sealeyetest.Location(loc)}

	in, err := sealeyetest.Parse[sinceInput](t, app, "show --since yesterday", opts...)
	if err != nil {
		t.Fatal(err)
	}

	if want := time.Date(2026, 12, 17, 0, 0, 0, 0, loc); !in.Since.Equal(want) {
		t.Errorf("got %v, want %v", in.Since, want)
	}

	in, err = sealeyetest.Parse[sinceInput](t, app, "show --since 2026-12-20", sealeyetest.Location(loc))
	if err != nil || !in.Since.Equal(time.Date(2026, 12, 20, 0, 0, 0, 0, loc)) {
		t.Errorf("got %v, %v", in.Since, err)
	}
}
