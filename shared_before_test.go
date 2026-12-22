package sealeye_test

import (
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

// Look is shared on the app, so its flags can come before the command's name.
type Look struct {
	Verbose int
	Color   bool
	Level   int
}

type lookInput struct{ Look }

func lookApp() *sealeye.App {
	return &sealeye.App{
		Name: "demo", Config: noFile(),
		Shared: sealeye.Share(func(b *sealeye.Binder, in *Look) {
			in.Color = true
			b.Count(&in.Verbose, "verbose", "v", "say more")
			b.Flag(&in.Color, "color", "", "colour the output").Negatable()
			b.Flag(&in.Level, "level", "l", "how much", sealeye.Range(1, 3)).Alias("lvl")
		}),
		Commands: sealeye.Commands{command("show", func(*sealeye.Binder, *lookInput) {})},
	}
}

// What the line said about a shared flag has to reach the command, whichever
// way the flag was typed and whether it came before or after the command's name.
func TestSharedFlagsTypedBeforeTheCommandKeepWhatTheLineSaid(t *testing.T) {
	t.Parallel()

	tests := map[string]Look{
		"show":                       {Color: true},
		"-v show":                    {Verbose: 1, Color: true},
		"-vv show":                   {Verbose: 2, Color: true},
		"--verbose --verbose show":   {Verbose: 2, Color: true},
		"--verbose=3 show":           {Verbose: 3, Color: true},
		"show -vv":                   {Verbose: 2, Color: true},
		"--no-color show":            {},
		"--color=false show":         {},
		"--no-color --color show":    {Color: true},
		"--level=2 show":             {Color: true, Level: 2},
		"-l 3 show":                  {Color: true, Level: 3},
		"--lvl 2 show":               {Color: true, Level: 2},
		"-vl 2 show":                 {Verbose: 1, Color: true, Level: 2},
		"-v --no-color --lvl 1 show": {Verbose: 1, Level: 1},
	}

	for line, want := range tests {
		t.Run(line, func(t *testing.T) {
			t.Parallel()

			got, err := resolve[lookInput](t, lookApp(), args(line))
			if err != nil {
				t.Fatal(err)
			}

			if got.Look != want {
				t.Errorf("\n got %+v\nwant %+v", got.Look, want)
			}
		})
	}
}

// A mistake in a shared flag names it as it was typed, or by its long name if
// it was typed as a short one.
func TestSharedFlagMistakesBeforeTheCommandNameTheFlagAsTyped(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"--level 9 show":      "--level 9 must be between 1 and 3",
		"--lvl 9 show":        "--lvl 9 must be between 1 and 3",
		"-l 9 show":           "--level 9 must be between 1 and 3",
		"--no-color=yes show": "--no-color takes no value",
		"--level -v show":     "--level needs a value",
	}

	for line, want := range tests {
		t.Run(line, func(t *testing.T) {
			t.Parallel()

			_, err := lookApp().Resolve(t.Context(), args(line))
			wantProblems(t, err, want)
		})
	}
}
