package sealeye_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

type runInput struct {
	File        string
	Dry         bool
	ProgramArgs []string
}

func runApp() *sealeye.App {
	return oneCommand(func(b *sealeye.Binder, in *runInput) {
		b.Flag(&in.Dry, "dry-run", "", "do nothing")
		b.Form(sealeye.Arg(&in.File, "file"))
		b.AfterDashes(&in.ProgramArgs, "program args")
	})
}

func TestAfterDashesKeepsWhatFollows(t *testing.T) {
	t.Parallel()

	tests := []struct {
		line     string
		wantFile string
		wantRest []string
		wantDry  bool
	}{
		{"do main.go -- --port 80", "main.go", []string{"--port", "80"}, false},
		{"do main.go --dry-run -- --dry-run", "main.go", []string{"--dry-run"}, true},
		{"do main.go -- --help -h --version", "main.go", []string{"--help", "-h", "--version"}, false},
		{"do main.go --", "main.go", nil, false},
		{"do main.go -- a -- b", "main.go", []string{"a", "--", "b"}, false},
	}

	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			t.Parallel()

			in, err := resolve[runInput](t, runApp(), args(tt.line))
			if err != nil {
				t.Fatal(err)
			}

			if in.File != tt.wantFile || !slices.Equal(in.ProgramArgs, tt.wantRest) || in.Dry != tt.wantDry {
				t.Errorf("got %+v; want file %q, rest %q, dry %v", in, tt.wantFile, tt.wantRest, tt.wantDry)
			}
		})
	}
}

func TestAfterDashesDoNotCountAsArguments(t *testing.T) {
	t.Parallel()

	_, err := runApp().Resolve(t.Context(), args("do -- a b"))
	wantProblems(t, err, "missing argument <file>")
}

func TestWithoutAfterDashesTheyAreArguments(t *testing.T) {
	t.Parallel()

	app := oneCommand(func(b *sealeye.Binder, in *struct{ Files []string }) {
		b.Form(sealeye.Args(&in.Files, "file"))
	})

	in, err := resolve[struct{ Files []string }](t, app, args("do a -- --b"))
	if err != nil || !slices.Equal(in.Files, []string{"a", "--b"}) {
		t.Errorf("got %v, %v", in.Files, err)
	}
}

func TestUnknownFlagHintsAtDashes(t *testing.T) {
	t.Parallel()

	_, err := runApp().Resolve(t.Context(), args("do main.go --port 80"))
	wantProblems(t, err, "unknown flag --port (to pass it on, put it after --)")

	plain := oneCommand(func(*sealeye.Binder, *struct{}) {})

	_, err = plain.Resolve(t.Context(), args("do --port"))
	wantProblems(t, err, "unknown flag --port")
}

func TestAfterDashesInHelp(t *testing.T) {
	t.Parallel()

	var page sealeye.HelpData

	for _, p := range runApp().Pages() {
		if p.Path == "demo do" {
			page = p
		}
	}

	if want := "demo do <file> [flags] [-- <program args>...]"; page.Usage != want {
		t.Errorf("usage %q; want %q", page.Usage, want)
	}

	if !slices.ContainsFunc(
		page.Args,
		func(e sealeye.HelpEntry) bool { return strings.Contains(e.Name, "program args") },
	) {
		t.Errorf("args %+v lack the program args", page.Args)
	}
}
