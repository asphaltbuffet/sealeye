package sealeye_test

import (
	"context"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/sealeyetest"
)

func TestNoConfigFlag(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		line string
		env  map[string]string
		want string
		open int
	}{
		"without it":         {line: "do", want: "py", open: 1},
		"the flag":           {line: "do --no-config", want: "go"},
		"the flag, anywhere": {line: "--no-config do", want: "go"},
		"the environment":    {line: "do", env: map[string]string{"DEMO_NO_CONFIG": "true"}, want: "go"},
		"turned off":         {line: "do", env: map[string]string{"DEMO_NO_CONFIG": "false"}, want: "py", open: 1},
		"a flag still wins":  {line: "do --no-config --lang c", want: "c"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			app := sourceApp()
			opened := countingConfig(app, mapSource{"language": {"py"}}, nil)

			inv := args(tt.line)
			inv.Env = tt.env

			got, err := resolve[sourceInput](t, app, inv)
			if err != nil || got.Lang != tt.want || len(*opened) != tt.open {
				t.Errorf("got %q, %v, opened %d times; want %q, %d", got.Lang, err, len(*opened), tt.want, tt.open)
			}
		})
	}
}

func TestNoConfigKeepsASourceTheHostGave(t *testing.T) {
	t.Parallel()

	inv := args("do --no-config")
	inv.Source = mapSource{"language": {"py"}}

	got, err := resolve[sourceInput](t, sourceApp(), inv)
	if err != nil || got.Lang != "py" {
		t.Errorf("got %q, %v", got.Lang, err)
	}
}

func TestChoosingAFileBeatsTheEnvironment(t *testing.T) {
	t.Parallel()

	app := sourceApp()
	opened := countingConfig(app, mapSource{"language": {"py"}}, nil)

	inv := args("do -c x")
	inv.Env = map[string]string{"DEMO_NO_CONFIG": "1"}

	got, err := resolve[sourceInput](t, app, inv)
	if err != nil || got.Lang != "py" || len(*opened) != 1 {
		t.Errorf("got %q, %v, opened %q", got.Lang, err, *opened)
	}
}

func TestNoConfigCannotChooseAFile(t *testing.T) {
	t.Parallel()

	app := sourceApp()
	opened := countingConfig(app, nil, nil)

	_, err := app.Resolve(t.Context(), args("do --no-config -c x"))
	wantProblems(t, err, "--config-file and --no-config cannot be used together")

	if len(*opened) != 0 {
		t.Errorf("opened %q", *opened)
	}
}

func TestNoConfigGivesAHandlerAnEmptySource(t *testing.T) {
	t.Parallel()

	var (
		source sealeye.Source
		err    error
	)

	app := &sealeye.App{Name: "demo", Config: noFile(), Commands: sealeye.Commands{
		&sealeye.Command[sealeye.None, sealeye.None]{
			Name: "do", Short: "do it",
			Run: func(_ context.Context, io *sealeye.IO, _ sealeye.None) (sealeye.None, error) {
				source, err = io.Source()

				return sealeye.None{}, nil
			},
		},
	}}
	countingConfig(app, mapSource{"a": {"b"}}, nil)

	if out := invoke(t, app, args("do --no-config")); out.Err != nil {
		t.Fatal(out.Err)
	}

	if err != nil {
		t.Fatal(err)
	}

	if _, ok := source.(sealeye.EmptySource); !ok {
		t.Fatalf("got %T", source)
	}

	if _, found, lookupErr := source.Lookup("a"); found || lookupErr != nil {
		t.Errorf("found %v, %v", found, lookupErr)
	}
}

func TestNoConfigFlagExistsOnlyWithAConfig(t *testing.T) {
	t.Parallel()

	app := oneCommand(func(*sealeye.Binder, *values) {})
	app.Config = nil

	_, err := app.Resolve(t.Context(), args("do --no-config"))
	wantProblems(t, err, "unknown flag --no-config")

	if out := invoke(t, sourceApp(), args("do --help")).stdout; !strings.Contains(out, "--no-config") {
		t.Errorf("help leaves it out:\n%s", out)
	}

	if out := invoke(t, app, args("do --help")).stdout; strings.Contains(out, "no-config") {
		t.Errorf("help shows it for an app without a config:\n%s", out)
	}
}

func TestNoConfigFlagOnANoConfigCommand(t *testing.T) {
	t.Parallel()

	cmd := newAoC()
	cmd.NoConfig = true
	app := appOf(cmd)
	countingConfig(app, nil, nil)

	if out := invoke(t, app, args("aoc --help")).stdout; strings.Contains(out, "no-config") {
		t.Errorf("help shows it:\n%s", out)
	}

	_, err := app.Resolve(t.Context(), args("aoc u --no-config"))
	wantProblems(t, err, "this command does not use a config file")
}

func TestNoConfigFlagCanBeRenamedOrRemoved(t *testing.T) {
	t.Parallel()

	names := sealeye.DefaultBuiltins()
	names.NoConfig = sealeye.FlagName{Long: "offline"}

	app := sourceApp()
	app.Builtins = &names
	countingConfig(app, mapSource{"language": {"py"}}, nil)

	if got, err := resolve[sourceInput](t, app, args("do --offline")); err != nil || got.Lang != "go" {
		t.Errorf("got %q, %v", got.Lang, err)
	}

	if got, err := resolve[sourceInput](t, app, sealeye.Invocation{
		Args: []string{"do"}, Env: map[string]string{"DEMO_NO_CONFIG": "1"},
	}); err != nil || got.Lang != "go" {
		t.Errorf("environment: got %q, %v", got.Lang, err)
	}

	_, err := app.Resolve(t.Context(), args("do --no-config"))
	wantProblems(t, err, "unknown flag --no-config")

	names.NoConfig = sealeye.FlagName{}
	app.Builtins = &names

	_, err = app.Resolve(t.Context(), args("do --offline"))
	wantProblems(t, err, "unknown flag --offline")
}

func TestCheckReportsANoConfigClash(t *testing.T) {
	t.Parallel()

	app := oneCommand(func(b *sealeye.Binder, in *values) { b.Flag(&in.A, "no-config", "", "") })

	errs := app.Check()
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "flag --no-config clashes") {
		t.Errorf("got %v", errs)
	}
}

// Completion doesn't reject a line, so a Suggest function may ask for the
// source of one that a normal run would. It must open no file then.
func TestNoConfigClashOpensNothingInCompletion(t *testing.T) {
	t.Parallel()

	var got error

	app := oneCommand(func(b *sealeye.Binder, in *values) {
		b.Flag(&in.A, "pick", "", "").Suggest(func(_ context.Context, io *sealeye.IO) ([]sealeye.Suggestion, error) {
			_, got = io.Source()

			return nil, nil
		})
	})
	opened := countingConfig(app, nil, nil)

	sealeyetest.Complete(t, app, "do --config-file x --no-config --pick ")

	if len(*opened) != 0 || got == nil || !strings.Contains(got.Error(), "cannot be used together") {
		t.Errorf("opened %q, error %v", *opened, got)
	}
}

// A malformed variable is a mistake to report, as for every other built-in flag,
// even when the line chooses a file.
func TestNoConfigEnvironmentMustBeABoolean(t *testing.T) {
	t.Parallel()

	app := sourceApp()
	opened := countingConfig(app, nil, nil)

	inv := args("do -c x")
	inv.Env = map[string]string{"DEMO_NO_CONFIG": "maybe"}

	_, err := app.Resolve(t.Context(), inv)
	wantProblems(t, err, `--no-config "maybe" (from DEMO_NO_CONFIG) is not true or false`)

	if len(*opened) != 0 {
		t.Errorf("opened %q", *opened)
	}
}
