package sealeye_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

func TestCheckAcceptsValidApp(t *testing.T) {
	t.Parallel()

	for _, err := range newTestApp().Check() {
		t.Error(err)
	}
}

func TestDefinitionIsReusable(t *testing.T) {
	t.Parallel()

	app := newTestApp()

	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			for range 2 {
				for _, err := range app.Check() {
					t.Error(err)
				}
			}
		})
	}

	wg.Wait()
}

type bare struct{}

type values struct {
	A, B, C string
	N       int
	List    []string
	Bools   [2]bool
	Map     map[int]string
}

func named(name string, aliases ...string) sealeye.CommandOrGroup {
	return &sealeye.Command[sealeye.None, sealeye.None]{Name: name, Aliases: aliases, Run: runNone}
}

func runNone(context.Context, *sealeye.IO, sealeye.None) (sealeye.None, error) {
	return sealeye.None{}, nil
}

func appOf(nodes ...sealeye.CommandOrGroup) *sealeye.App {
	return &sealeye.App{Name: "demo", Config: noFile(), Commands: nodes}
}

func TestCheckReportsProblems(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		app  *sealeye.App
		want string
	}{
		"duplicate flag": {
			oneCommand(func(b *sealeye.Binder, in *values) {
				b.Flag(&in.A, "lang", "", "")
				b.Flag(&in.B, "lang", "", "")
			}),
			"demo do: flag --lang is declared twice",
		},
		"duplicate short flag": {
			oneCommand(func(b *sealeye.Binder, in *values) {
				b.Flag(&in.A, "lang", "l", "")
				b.Flag(&in.B, "long", "l", "")
			}),
			"demo do: short flag -l is used by --lang and --long",
		},
		"built-in flag": {
			oneCommand(func(b *sealeye.Binder, in *values) { b.Flag(&in.A, "json", "", "") }),
			"demo do: flag --json clashes with a built-in flag",
		},
		"built-in short flag": {
			oneCommand(func(b *sealeye.Binder, in *values) { b.Flag(&in.A, "quick", "q", "") }),
			"demo do: short flag -q of --quick clashes with a built-in flag",
		},
		"long short flag": {
			oneCommand(func(b *sealeye.Binder, in *values) { b.Flag(&in.A, "about", "ab", "") }),
			`demo do: short flag "ab" must be one character`,
		},
		"unnamed flag": {
			oneCommand(func(b *sealeye.Binder, in *values) { b.Flag(&in.A, "", "a", "") }),
			"demo do: a flag has no name",
		},
		"command names": {
			appOf(named("solve", "s"), named("sync", "s")),
			`demo: "s" names both solve and sync`,
		},
		"command called help": {
			appOf(named("help")),
			`demo: "help" is a built-in command`,
		},
		"overlapping shapes": {
			oneCommand(func(b *sealeye.Binder, in *values) {
				b.Form(sealeye.Arg(&in.A, "a"))
				b.Form(sealeye.Arg(&in.B, "b"))
			}),
			"demo do: argument shapes <a> and <b> accept the same number of arguments",
		},
		"argument after a list": {
			oneCommand(func(b *sealeye.Binder, in *values) {
				b.Form(sealeye.Args(&in.List, "a"), sealeye.Arg(&in.B, "b"))
			}),
			"demo do: <b> cannot follow <a>",
		},
		"required after optional": {
			oneCommand(func(b *sealeye.Binder, in *values) {
				b.Form(sealeye.Arg(&in.A, "a").Optional(), sealeye.Arg(&in.B, "b"))
			}),
			"demo do: <b> cannot follow <a>",
		},
		"default breaks its rule": {
			oneCommand(func(b *sealeye.Binder, in *values) {
				in.N = -1
				b.Flag(&in.N, "num", "", "", sealeye.Min(1))
			}),
			"demo do: default for --num must be at least 1",
		},
		"unsupported flag type": {
			oneCommand(func(b *sealeye.Binder, in *values) { b.Flag(&in.Map, "m", "", "") }),
			"demo do: flag --m has unsupported type map[int]string",
		},
		"unsupported argument type": {
			oneCommand(func(b *sealeye.Binder, in *values) { b.Form(sealeye.Arg(&in.Map, "m")) }),
			"demo do: argument <m> has unsupported type map[int]string",
		},
		"unknown exclusive flag": {
			oneCommand(func(b *sealeye.Binder, _ *values) { b.Exclusive("x") }),
			"demo do: Exclusive names unknown flag --x",
		},
		"result without text": {
			appOf(&sealeye.Command[sealeye.None, bare]{
				Name: "do",
				Run:  func(context.Context, *sealeye.IO, sealeye.None) (bare, error) { return bare{}, nil },
			}),
			"demo do: result type sealeye_test.bare has no WriteText method",
		},
		"missing Run": {
			appOf(&sealeye.Command[sealeye.None, sealeye.None]{Name: "do"}),
			"demo do: Run is missing",
		},
		"missing name": {
			appOf(named("")),
			"demo: command has no name",
		},
		"missing app name": {
			&sealeye.App{Commands: sealeye.Commands{named("do")}},
			"app has no name",
		},
		"group as root": {
			&sealeye.App{Name: "demo", Root: &sealeye.Group{}},
			"demo: Root must be a command, not a group",
		},
		"flag with two kinds of suggestions": {
			oneCommand(func(b *sealeye.Binder, in *values) { b.Flag(&in.A, "a", "", "").Suggest(noValues).Files() }),
			"demo do: flag --a has both Suggest and Files",
		},
		"argument with two kinds of suggestions": {
			oneCommand(
				func(b *sealeye.Binder, in *values) { b.Form(sealeye.Arg(&in.A, "a").Files().Suggest(noValues)) },
			),
			"demo do: argument <a> has both Suggest and Files",
		},
		"built-in command": {
			appOf(named("completion")),
			`demo: "completion" is a built-in command; use App.Builtins to rename or remove it`,
		},
		"alias of a built-in command": {
			appOf(named("do", "man")),
			`demo: "man" is a built-in command; use App.Builtins to rename or remove it`,
		},
		"built-in commands with one name": {
			&sealeye.App{Name: "demo", Builtins: &sealeye.Builtins{Completion: "x", Man: "x"}},
			`demo: "x" names two built-in commands`,
		},
		"built-in command named help": {
			&sealeye.App{Name: "demo", Builtins: &sealeye.Builtins{Help: sealeye.FlagName{Long: "help"}, Man: "help"}},
			`demo: "help" names two built-in commands`,
		},
		"app name with a space": {
			&sealeye.App{Name: "x y", Commands: sealeye.Commands{named("do")}},
			`app name "x y" can only have letters, digits, ".", "_" and "-", and not start with "-"`,
		},
		"clashing built-in flags": {
			&sealeye.App{Name: "demo", Commands: sealeye.Commands{named("do")}, Builtins: &sealeye.Builtins{
				JSON: sealeye.FlagName{Long: "json", Short: "j"}, Plain: sealeye.FlagName{Long: "json"},
			}},
			"demo: flag --json is declared twice",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			errs := tt.app.Check()
			if len(errs) != 1 {
				t.Fatalf("got %d problems, want 1: %v", len(errs), errs)
			}

			if errs[0].Error() != tt.want {
				t.Errorf("\n got %s\nwant %s", errs[0], tt.want)
			}
		})
	}
}

func TestCheckAcceptsOrdinaryVariations(t *testing.T) {
	t.Parallel()

	tests := map[string]*sealeye.App{
		"unset flag whose rule rejects zero": oneCommand(func(b *sealeye.Binder, in *values) {
			b.Flag(&in.N, "num", "", "", sealeye.Min(1))
		}),
		"shape without arguments": oneCommand(func(b *sealeye.Binder, in *values) {
			b.Form()
			b.Form(sealeye.Arg(&in.A, "a"), sealeye.Args(&in.List, "rest").Optional())
		}),
		"renamed built-in": {
			Name:     "demo",
			Builtins: &sealeye.Builtins{Help: sealeye.FlagName{Long: "help"}},
			Commands: sealeye.Commands{doCommand(func(b *sealeye.Binder, in *values) {
				b.Flag(&in.A, "json", "j", "")
			})},
		},
		"root command without a name": {Name: "demo", Root: named("")},
	}

	for name, app := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			for _, err := range app.Check() {
				t.Error(err)
			}
		})
	}
}

func TestDefaultBuiltins(t *testing.T) {
	t.Parallel()

	got := sealeye.DefaultBuiltins()

	want := sealeye.Builtins{
		Help:     sealeye.FlagName{Long: "help", Short: "h"},
		Version:  sealeye.FlagName{Long: "version"},
		Quiet:    sealeye.FlagName{Long: "quiet", Short: "q"},
		JSON:     sealeye.FlagName{Long: "json", Short: "j"},
		Plain:    sealeye.FlagName{Long: "plain"},
		NoConfig: sealeye.FlagName{Long: "no-config"},

		Completion: "completion", Man: "man",
	}
	if got != want {
		t.Errorf("got %+v", got)
	}
}

func TestCheckNamesNestedCommands(t *testing.T) {
	t.Parallel()

	app := newTestApp()
	app.Commands = sealeye.Commands{&sealeye.Group{Name: "add", Commands: sealeye.Commands{
		doCommand(func(b *sealeye.Binder, _ *values) { b.Exclusive("x") }),
	}}}

	errs := app.Check()
	if len(errs) != 1 || !strings.HasPrefix(errs[0].Error(), "demo add do: ") {
		t.Errorf("got %v", errs)
	}
}

func noValues(context.Context, *sealeye.IO) ([]sealeye.Suggestion, error) { return nil, nil }
