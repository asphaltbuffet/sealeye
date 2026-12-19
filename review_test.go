package sealeye_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

type writeRecorder []byte

func (w *writeRecorder) Write(p []byte) (int, error) {
	*w = append(*w, p...)

	return len(p), nil
}

func TestAnyErrorAfterInterruptIsAnInterruption(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		err    error
		code   int
		stderr string
	}{
		"plain error": {errors.New("signal: killed"), 130, ""},
		"own code":    {sealeye.WithCode(4, errors.New("half done")), 4, "demo: half done\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithCancel(t.Context())
			app := handlerApp(func(context.Context, *sealeye.IO) (string, error) {
				cancel()

				return "", tt.err
			})

			var stderr writeRecorder

			got := app.Invoke(ctx, sealeye.Invocation{Args: []string{"do"}, Stderr: &stderr})
			if got.Code != tt.code || string(stderr) != tt.stderr {
				t.Errorf("code %d, stderr %q", got.Code, stderr)
			}
		})
	}
}

func TestIgnoredWriteErrorIsReported(t *testing.T) {
	t.Parallel()

	app := handlerApp(func(_ context.Context, io *sealeye.IO) (sealeye.None, error) {
		fmt.Fprintln(io.Out, "hi")

		return sealeye.None{}, nil
	})

	var stderr writeRecorder

	got := app.Invoke(t.Context(), sealeye.Invocation{Args: []string{"do"}, Stdout: brokenWriter{}, Stderr: &stderr})
	if got.Code != 1 || string(stderr) != "demo: writing output: disk full\n" {
		t.Errorf("code %d, stderr %q", got.Code, stderr)
	}
}

func TestValueThatStartsWithADash(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"-hello", "-Ix y", "-qz", "--nope"} {
		got, err := resolve[syntaxInput](t, syntaxApp(), sealeye.Invocation{Args: []string{"do", "-l", value}})
		if err != nil || got.Lang != value {
			t.Errorf("%q: got %+v, %v", value, got, err)
		}
	}

	for _, flag := range []string{"-h", "-Iq", "-I=false", "-Ilgo", "-vv", "--json", "--quiet=2", "--"} {
		_, err := syntaxApp().Resolve(t.Context(), sealeye.Invocation{Args: []string{"do", "-l", flag}})

		usage, ok := errors.AsType[*sealeye.UsageError](err)
		if !ok || !slices.Contains(usage.Problems, "--lang needs a value") {
			t.Errorf("%q: got %v", flag, err)
		}
	}
}

func TestArgsRulesCheckEachValue(t *testing.T) {
	t.Parallel()

	app := oneCommand(func(b *sealeye.Binder, in *struct{ N []int }) {
		b.Form(sealeye.Args(&in.N, "n", sealeye.Range(1, 5)))
	})

	if _, err := resolve[struct{ N []int }](t, app, args("do 1 5")); err != nil {
		t.Error(err)
	}

	_, err := app.Resolve(t.Context(), args("do 1 9 2"))
	wantProblems(t, err, "<n> 9 must be between 1 and 5")
}

func TestCheckReportsUnreadableConfigKey(t *testing.T) {
	t.Parallel()

	app := oneCommand(func(b *sealeye.Binder, in *values) { b.Flag(&in.A, "lang", "", "").Config("language") })
	app.Config = nil

	errs := app.Check()
	if len(errs) != 1 ||
		errs[0].Error() != `demo do: flag --lang reads config key "language" but the app has no config` {
		t.Errorf("got %v", errs)
	}
}
