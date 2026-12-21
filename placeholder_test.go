package sealeye_test

import (
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

type placeInput struct {
	When  string
	Host  string
	Loud  bool
	Level int
}

func placeApp(mark func(*sealeye.FlagSpec) *sealeye.FlagSpec) *sealeye.App {
	return oneCommand(func(b *sealeye.Binder, in *placeInput) {
		b.Flag(&in.Host, "host", "", "where to connect")
		mark(b.Flag(&in.When, "when", "", "day of the sighting"))
	})
}

func TestPlaceholderReplacesTypeInHelp(t *testing.T) {
	t.Parallel()

	app := placeApp(func(f *sealeye.FlagSpec) *sealeye.FlagSpec { return f.Placeholder("DATE") })
	out := invoke(t, app, args("do --help")).stdout

	if !strings.Contains(out, "--when DATE") {
		t.Errorf("placeholder missing:\n%s", out)
	}

	if !strings.Contains(out, "--host string") {
		t.Errorf("flag without placeholder changed:\n%s", out)
	}

	var typ string

	for _, p := range app.Pages() {
		for _, e := range p.Flags {
			if e.Name == "when" {
				typ = e.Type
			}
		}
	}

	if typ != "DATE" {
		t.Errorf("HelpEntry.Type = %q, want DATE", typ)
	}
}

func TestPlaceholderInManPage(t *testing.T) {
	t.Parallel()

	app := placeApp(func(f *sealeye.FlagSpec) *sealeye.FlagSpec { return f.Placeholder("DATE") })

	out := invoke(t, app, args("man")).stdout
	if !strings.Contains(out, "DATE") {
		t.Errorf("man page lacks placeholder:\n%s", out)
	}
}

func TestCheckReportsPlaceholderOnFlagWithoutValue(t *testing.T) {
	t.Parallel()

	for name, app := range map[string]*sealeye.App{
		"boolean": oneCommand(func(b *sealeye.Binder, in *placeInput) {
			b.Flag(&in.Loud, "loud", "", "").Placeholder("X")
		}),
		"counting": oneCommand(func(b *sealeye.Binder, in *placeInput) {
			b.Count(&in.Level, "verbose", "v", "").Placeholder("X")
		}),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			errs := app.Check()
			if len(errs) != 1 || !strings.Contains(errs[0].Error(), "has a placeholder but takes no value") {
				t.Errorf("got %v", errs)
			}
		})
	}
}
