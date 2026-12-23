package sealeye_test

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/sealeyetest"
)

type listFlags struct{ All bool }

func listCommand() sealeye.CommandOrGroup {
	return &sealeye.Command[listFlags, string]{
		Name: "list",
		Input: func(b *sealeye.Binder, in *listFlags) {
			b.Flag(&in.All, "all", "a", "include everything")
		},
		Run: func(_ context.Context, _ *sealeye.IO, in listFlags) (string, error) {
			return "listed all=" + strconv.FormatBool(in.All), nil
		},
	}
}

func defaultApp() *sealeye.App {
	return appOf(&sealeye.Group{
		Name:     "charts",
		Default:  "list",
		Commands: sealeye.Commands{listCommand(), shown("fetch", "fetch charts", false)},
	})
}

func TestBareGroupRunsItsDefault(t *testing.T) {
	t.Parallel()

	got := invoke(t, defaultApp(), args("charts"))
	if got.Code != 0 || !strings.Contains(got.stdout, "listed all=false") {
		t.Errorf("code %d, stdout %q, stderr %q", got.Code, got.stdout, got.stderr)
	}
}

func TestBareGroupPassesFlagsToItsDefault(t *testing.T) {
	t.Parallel()

	got := invoke(t, defaultApp(), args("charts --all"))
	if got.Code != 0 || !strings.Contains(got.stdout, "listed all=true") {
		t.Errorf("code %d, stdout %q, stderr %q", got.Code, got.stdout, got.stderr)
	}
}

func TestStrayWordAfterGroupIsAnUnknownCommand(t *testing.T) {
	t.Parallel()

	got := invoke(t, defaultApp(), args("charts fetsh"))
	if got.Code == 0 || strings.Contains(got.stdout, "listed") {
		t.Fatalf("ran the default: code %d, stdout %q", got.Code, got.stdout)
	}

	for _, want := range []string{`unknown command "fetsh"`, `"fetch"`} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, got.stderr)
		}
	}
}

func TestHelpOfAGroupWithADefaultShowsTheGroup(t *testing.T) {
	t.Parallel()

	for _, line := range []string{"charts --help", "help charts"} {
		got := invoke(t, defaultApp(), args(line))
		if got.Code != 0 || strings.Contains(got.stdout, "listed") ||
			!strings.Contains(got.stdout, "Available Commands:") {
			t.Errorf("%s: code %d, stdout %q", line, got.Code, got.stdout)
		}
	}
}

func TestGroupWithoutDefaultStillShowsHelp(t *testing.T) {
	t.Parallel()

	app := appOf(&sealeye.Group{Name: "charts", Commands: sealeye.Commands{listCommand()}})

	got := invoke(t, app, args("charts"))
	if got.Code != 0 || !strings.Contains(got.stdout, "Available Commands:") {
		t.Errorf("code %d, stdout %q", got.Code, got.stdout)
	}
}

func TestDefaultGetsTheSharedFlagsOfItsGroup(t *testing.T) {
	t.Parallel()

	app := appOf(&sealeye.Group{
		Name: "team", Default: "lend", Shared: shareTeam(),
		Commands: sealeye.Commands{
			&sealeye.Command[teamLendInput, string]{
				Name: "lend",
				Run: func(_ context.Context, _ *sealeye.IO, in teamLendInput) (string, error) {
					return "team=" + in.Name, nil
				},
			},
		},
	})

	for _, line := range []string{"team --team crew", "team --team=crew"} {
		got := invoke(t, app, args(line))
		if got.Code != 0 || !strings.Contains(got.stdout, "team=crew") {
			t.Errorf("%s: code %d, stdout %q, stderr %q", line, got.Code, got.stdout, got.stderr)
		}
	}
}

func TestDeprecatedDefaultWarnsOnABareRun(t *testing.T) {
	t.Parallel()

	app := appOf(&sealeye.Group{Name: "charts", Default: "list", Commands: sealeye.Commands{
		&sealeye.Command[sealeye.None, string]{
			Name: "list", Deprecated: "use fetch",
			Run: func(context.Context, *sealeye.IO, sealeye.None) (string, error) { return "listed", nil },
		},
	}})

	got := invoke(t, app, args("charts"))
	if got.Code != 0 || !strings.Contains(got.stderr, "use fetch") {
		t.Errorf("code %d, stdout %q, stderr %q", got.Code, got.stdout, got.stderr)
	}
}

func defaultCommand(mutate func(*sealeye.Command[listFlags, string])) *sealeye.Command[listFlags, string] {
	c := listCommand().(*sealeye.Command[listFlags, string])
	mutate(c)

	return c
}

func TestCheckReportsABadDefault(t *testing.T) {
	t.Parallel()

	group := func(def string, nodes ...sealeye.CommandOrGroup) *sealeye.App {
		return appOf(&sealeye.Group{Name: "charts", Default: def, Commands: nodes})
	}

	tests := map[string]struct {
		app  *sealeye.App
		want string
	}{
		"no such command": {
			group("lst", listCommand()),
			`demo charts: default "lst" is not a command of the group`,
		},
		"an alias is not the name": {
			group("ls", defaultCommand(func(c *sealeye.Command[listFlags, string]) { c.Aliases = []string{"ls"} })),
			`demo charts: default "ls" is not a command of the group`,
		},
		"a group": {
			group("inner", &sealeye.Group{Name: "inner", Commands: sealeye.Commands{listCommand()}}),
			`demo charts: default "inner" is a group, not a command`,
		},
		"takes arguments": {
			group("list", defaultCommand(func(c *sealeye.Command[listFlags, string]) {
				c.Input = func(b *sealeye.Binder, _ *listFlags) { b.Form(sealeye.Arg(new(string), "name")) }
			})),
			`demo charts: default "list" takes arguments`,
		},
		"hidden": {
			group("list", defaultCommand(func(c *sealeye.Command[listFlags, string]) { c.Hidden = true })),
			`demo charts: default "list" is hidden`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var got []string

			for _, err := range tt.app.Check() {
				got = append(got, err.Error())
			}

			if !slices.Contains(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCheckAcceptsADeprecatedDefaultInASection(t *testing.T) {
	t.Parallel()

	app := appOf(&sealeye.Group{Name: "charts", Default: "list", Commands: sealeye.Commands{
		sealeye.Section(
			"Reading",
			defaultCommand(func(c *sealeye.Command[listFlags, string]) { c.Deprecated = "use fetch" }),
		),
	}})

	if errs := app.Check(); len(errs) > 0 {
		t.Errorf("got %v", errs)
	}
}

func TestGroupHelpMarksTheDefault(t *testing.T) {
	t.Parallel()

	out := invoke(t, defaultApp(), args("charts --help")).stdout

	var marked []string

	for line := range strings.SplitSeq(out, "\n") {
		if strings.Contains(line, "(default)") {
			marked = append(marked, strings.Fields(line)[0])
		}
	}

	if !slices.Equal(marked, []string{"list"}) {
		t.Errorf("marked %q in:\n%s", marked, out)
	}

	if !strings.Contains(out, "demo charts <command> [flags]") {
		t.Errorf("usage line changed:\n%s", out)
	}
}

func TestHelpDataSaysWhichCommandIsTheDefault(t *testing.T) {
	t.Parallel()

	for _, page := range defaultApp().Pages() {
		if page.Path != "demo charts" {
			continue
		}

		for _, e := range page.Commands {
			if e.IsDefault != (e.Name == "list") {
				t.Errorf("%s: IsDefault is %v", e.Name, e.IsDefault)
			}
		}

		return
	}

	t.Fatal("no page for the group")
}

func TestCompletionAtAGroupWithADefault(t *testing.T) {
	t.Parallel()

	app := defaultApp()

	if got := sealeyetest.Complete(
		t,
		app,
		"charts ",
	).Values; !slices.Equal(got, []string{"list", "fetch"}) &&
		!slices.Equal(got, []string{"fetch", "list"}) {
		t.Errorf("commands: got %q", got)
	}

	if got := sealeyetest.Complete(t, app, "charts --a").Values; !slices.Equal(got, []string{"--all"}) {
		t.Errorf("the default's flags: got %q", got)
	}
}

func TestManPageSaysWhichCommandIsTheDefault(t *testing.T) {
	t.Parallel()

	page := invoke(t, defaultApp(), args("man")).stdout

	if n := strings.Count(page, "Default command of demo charts."); n != 1 {
		t.Errorf("said %d times in:\n%s", n, page)
	}

	i := strings.Index(page, ".SS demo charts list")
	if i < 0 || !strings.Contains(page[i:], "Default command of demo charts.") {
		t.Errorf("not under the default's heading:\n%s", page)
	}
}

func TestCompletionAfterTheDefaultTookAFlagOffersNoCommands(t *testing.T) {
	t.Parallel()

	got := sealeyetest.Complete(t, defaultApp(), "charts --all ").Values
	if slices.Contains(got, "list") || slices.Contains(got, "fetch") {
		t.Errorf("got %q", got)
	}
}

func TestShortFlagClusterReachesTheDefault(t *testing.T) {
	t.Parallel()

	for _, line := range []string{"charts -qa", "charts -aq"} {
		got := invoke(t, defaultApp(), args(line))
		if got.Code != 0 || !strings.Contains(got.stdout, "listed all=true") {
			t.Errorf("%s: code %d, stdout %q, stderr %q", line, got.Code, got.stdout, got.stderr)
		}
	}
}

func TestHelpShowsTheGroupWhateverTheOrder(t *testing.T) {
	t.Parallel()

	for _, line := range []string{"charts --help --all", "charts --all --help", "charts -ha"} {
		got := invoke(t, defaultApp(), args(line))
		if got.Code != 0 || strings.Contains(got.stdout, "listed") ||
			!strings.Contains(got.stdout, "Available Commands:") {
			t.Errorf("%s: code %d, stdout %q, stderr %q", line, got.Code, got.stdout, got.stderr)
		}
	}
}

func TestHelpTurnedOffRunsTheDefault(t *testing.T) {
	t.Parallel()

	for _, line := range []string{"charts --help=false", "charts --help=false --all"} {
		got := invoke(t, defaultApp(), args(line))
		if got.Code != 0 || !strings.Contains(got.stdout, "listed") {
			t.Errorf("%s: code %d, stdout %q, stderr %q", line, got.Code, got.stdout, got.stderr)
		}
	}
}
