package sealeye_test

import (
	"context"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

func TestCompletionCommand(t *testing.T) {
	t.Parallel()

	for _, shell := range []string{"bash", "zsh", "fish"} {
		app := newTestApp()
		app.Around = func(context.Context, *sealeye.IO, func(context.Context) error) error {
			t.Error("Around was called")

			return nil
		}

		plain := invoke(t, app, args("completion "+shell))
		if plain.Code != 0 || plain.stderr != "" || !strings.Contains(plain.stdout, "__complete "+shell) {
			t.Errorf("%s: code %d, stderr %q, stdout:\n%s", shell, plain.Code, plain.stderr, plain.stdout)
		}

		if strings.Contains(plain.stdout, "NAME") || strings.Contains(plain.stdout, "FUNC") {
			t.Errorf("%s: a placeholder is left in:\n%s", shell, plain.stdout)
		}

		quiet := args("completion " + shell + " -qq")
		quiet.Env = map[string]string{"DEMO_JSON": "1"}
		invoke(t, app, quiet).want(t, 0, plain.stdout, "")
	}

	if got := invoke(t, newTestApp(), args("completion tcsh")); got.Code != 2 {
		t.Errorf("code %d, want 2", got.Code)
	}
}

func TestCompletionFunctionName(t *testing.T) {
	t.Parallel()

	app := newTestApp()
	app.Name = "my-tool.x"

	got := invoke(t, app, args("completion bash")).stdout
	if !strings.Contains(got, "complete -o default -F _my_tool_x my-tool.x\n") {
		t.Errorf("got:\n%s", got)
	}
}

func TestBuiltinCommandNames(t *testing.T) {
	t.Parallel()

	names := sealeye.DefaultBuiltins()
	names.Completion = "shell-setup"

	app := newTestApp()
	app.Builtins = &names

	if got := invoke(t, app, args("shell-setup bash")); got.Code != 0 || got.stdout == "" {
		t.Errorf("renamed: code %d, stdout %q", got.Code, got.stdout)
	}

	names.Completion = ""

	for _, line := range []string{"completion bash", "__complete fish x"} {
		if got := invoke(t, app, args(line)); got.Code != 2 || !strings.Contains(got.stderr, "unknown command") {
			t.Errorf("%s: code %d, stderr %q", line, got.Code, got.stderr)
		}
	}
}

func TestCompletionOfAppWithoutSubcommands(t *testing.T) {
	t.Parallel()

	app := &sealeye.App{Name: "demo", Root: &sealeye.Command[values, string]{
		Input: func(b *sealeye.Binder, in *values) { b.Form(sealeye.Arg(&in.A, "a")) },
		Run:   func(_ context.Context, _ *sealeye.IO, in values) (string, error) { return in.A, nil },
	}}

	if help := invoke(t, app, args("--help")).stdout; strings.Contains(help, "ompletion") {
		t.Errorf("help mentions completion:\n%s", help)
	}

	if got := invoke(t, app, args("completion bash")); got.Code != 0 || !strings.Contains(got.stdout, "complete -o") {
		t.Errorf("code %d, stdout %q", got.Code, got.stdout)
	}

	invoke(t, app, args("-- completion")).want(t, 0, "completion\n", "")
}
