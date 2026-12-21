package sealeye_test

import (
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

type colorInput struct{ Color bool }

func colorApp() *sealeye.App {
	return oneCommand(func(b *sealeye.Binder, in *colorInput) {
		in.Color = true
		b.Flag(&in.Color, "color", "", "colour the result").Negatable()
	})
}

func TestNegatableFlag(t *testing.T) {
	t.Parallel()

	for line, want := range map[string]bool{
		"do":                    true,
		"do --no-color":         false,
		"do --color":            true,
		"do --color=false":      false,
		"do --color --no-color": false,
		"do --no-color --color": true,
	} {
		t.Run(line, func(t *testing.T) {
			t.Parallel()

			got, err := resolve[colorInput](t, colorApp(), args(line))
			if err != nil {
				t.Fatal(err)
			}

			if got.Color != want {
				t.Errorf("Color = %v, want %v", got.Color, want)
			}
		})
	}
}

func TestNegativeFormTakesNoValue(t *testing.T) {
	t.Parallel()

	_, err := resolve[colorInput](t, colorApp(), args("do --no-color=false"))
	wantProblems(t, err, "--no-color takes no value")
}

func TestNegativeFormIsOptIn(t *testing.T) {
	t.Parallel()

	app := oneCommand(func(b *sealeye.Binder, in *colorInput) {
		b.Flag(&in.Color, "color", "", "")
	})

	_, err := resolve[colorInput](t, app, args("do --no-color"))
	wantProblems(t, err, "unknown flag --no-color")
}

func TestHintNamesNegativeForm(t *testing.T) {
	t.Parallel()

	_, err := resolve[colorInput](t, colorApp(), args("do --no-colr"))
	wantProblems(t, err, "unknown flag --no-colr (did you mean --no-color?)")
}

func TestCheckReportsNegatableMistakes(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		app  *sealeye.App
		want string
	}{
		"not boolean": {
			oneCommand(func(b *sealeye.Binder, in *values) {
				b.Flag(&in.A, "lang", "", "").Negatable()
			}),
			"demo do: flag --lang is negatable but not boolean",
		},
		"clash with declared negative": {
			oneCommand(func(b *sealeye.Binder, in *values) {
				b.Flag(&in.Bools[0], "color", "", "").Negatable()
				b.Flag(&in.Bools[1], "no-color", "", "")
			}),
			"demo do: flag --no-color clashes with the negative form of --color",
		},
		"clash declared first": {
			oneCommand(func(b *sealeye.Binder, in *values) {
				b.Flag(&in.Bools[1], "no-color", "", "")
				b.Flag(&in.Bools[0], "color", "", "").Negatable()
			}),
			"demo do: flag --no-color clashes with the negative form of --color",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			errs := tt.app.Check()
			if len(errs) != 1 || errs[0].Error() != tt.want {
				t.Errorf("got %v, want %q", errs, tt.want)
			}
		})
	}
}

func TestHelpShowsNegativeForm(t *testing.T) {
	t.Parallel()

	got := invoke(t, colorApp(), args("do --help"))
	if !strings.Contains(got.stdout, "      --[no-]color   colour the result (default true)\n") {
		t.Errorf("help has no --[no-]color line:\n%s", got.stdout)
	}
}

func TestManPageShowsNegativeForm(t *testing.T) {
	t.Parallel()

	got := invoke(t, colorApp(), args("man"))
	if !strings.Contains(got.stdout, `\-\-[no\-]color`) {
		t.Errorf("manual page has no --[no-]color:\n%s", got.stdout)
	}
}
