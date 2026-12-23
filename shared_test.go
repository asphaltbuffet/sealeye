package sealeye_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/sealeyetest"
)

type Store struct{ DB, As string }

type Team struct{ Name string }

type lendInput struct {
	Store

	Item string
}

type teamLendInput struct {
	Store
	Team

	Item string
}

type plainInput struct{ Item string }

func shareStore() *sealeye.SharedFlags {
	return sealeye.Share(func(b *sealeye.Binder, in *Store) {
		in.DB = "lib.db"
		b.Flag(&in.DB, "db", "d", "database file").Env("DEMO_DB")
		b.Flag(&in.As, "as", "", "act as this user").Config("as")
	})
}

func shareTeam() *sealeye.SharedFlags {
	return sealeye.Share(func(b *sealeye.Binder, in *Team) {
		b.Flag(&in.Name, "team", "", "team name")
	})
}

func command[In any](name string, input func(*sealeye.Binder, *In)) *sealeye.Command[In, string] {
	return &sealeye.Command[In, string]{
		Name: name, Short: name + " it", Input: input,
		Run: func(context.Context, *sealeye.IO, In) (string, error) { return "done", nil },
	}
}

// sharedApp shares Store on the app and Team on the group "team".
func sharedApp() *sealeye.App {
	item := func(b *sealeye.Binder, in *string) { b.Flag(in, "item", "", "") }

	return &sealeye.App{
		Name: "demo", Config: noFile(), Shared: shareStore(),
		Commands: sealeye.Commands{
			command("lend", func(b *sealeye.Binder, in *lendInput) { item(b, &in.Item) }),
			command("count", func(b *sealeye.Binder, in *plainInput) { item(b, &in.Item) }),
			&sealeye.Group{
				Name: "team", Shared: shareTeam(),
				Commands: sealeye.Commands{
					command("lend", func(b *sealeye.Binder, in *teamLendInput) { item(b, &in.Item) }),
				},
			},
		},
	}
}

func TestSharedFlagsFillTheEmbeddedStruct(t *testing.T) {
	t.Parallel()

	tests := map[string]teamLendInput{
		"lend":                                 {Store: Store{DB: "lib.db"}},
		"lend --db x --item book":              {Store: Store{DB: "x"}, Item: "book"},
		"--db x lend":                          {Store: Store{DB: "x"}},
		"-d x lend --as ann":                   {Store: Store{DB: "x", As: "ann"}},
		"--db x team --team red lend":          {Store: Store{DB: "x"}, Team: Team{Name: "red"}},
		"team lend --team red --db=y":          {Store: Store{DB: "y"}, Team: Team{Name: "red"}},
		"--db x --db y lend":                   {Store: Store{DB: "y"}},
		"--db x lend --db y":                   {Store: Store{DB: "y"}},
		"team --team red lend --item pen -d z": {Store: Store{DB: "z"}, Team: Team{Name: "red"}, Item: "pen"},
	}

	for line, want := range tests {
		t.Run(line, func(t *testing.T) {
			t.Parallel()

			got, err := resolveLend(t, line)
			if err != nil {
				t.Fatal(err)
			}

			if got != want {
				t.Errorf("\n got %+v\nwant %+v", got, want)
			}
		})
	}
}

func TestSharedFlagsComeFromEnvironmentAndConfig(t *testing.T) {
	t.Parallel()

	inv := args("lend")
	inv.Env = map[string]string{"DEMO_DB": "env.db"}
	inv.Source = mapSource{"as": {"ann"}}

	got, err := resolve[lendInput](t, sharedApp(), inv)
	if err != nil {
		t.Fatal(err)
	}

	if want := (Store{DB: "env.db", As: "ann"}); got.Store != want {
		t.Errorf("got %+v, want %+v", got.Store, want)
	}
}

func TestCommandWithoutTheSharedStructRejectsItsFlags(t *testing.T) {
	t.Parallel()

	for _, line := range []string{"count --db x", "--db x count", "-d x count", "--team red team lend"} {
		t.Run(line, func(t *testing.T) {
			t.Parallel()

			_, err := sharedApp().Resolve(t.Context(), args(line))

			want := "unknown flag --db"
			if line == "--team red team lend" {
				want = "put --team after the command name"
			}

			wantProblems(t, err, want)
		})
	}
}

type hidden struct{ DB string }

type hiddenInput struct{ hidden }

type pointerInput struct{ *Store }

func TestCheckReportsSharedFlagMistakes(t *testing.T) {
	t.Parallel()

	appSharing := func(shared *sealeye.SharedFlags, nodes ...sealeye.CommandOrGroup) *sealeye.App {
		return &sealeye.App{Name: "demo", Config: noFile(), Shared: shared, Commands: nodes}
	}
	own := func(name, short string) sealeye.CommandOrGroup {
		return command("do", func(b *sealeye.Binder, in *values) { b.Flag(&in.A, name, short, "") })
	}

	tests := map[string]struct {
		app  *sealeye.App
		want string
	}{
		"command uses a shared name": {
			appSharing(shareStore(), own("db", "")),
			"demo do: flag --db clashes with a shared flag",
		},
		"command uses a shared short name": {
			appSharing(shareStore(), own("dir", "d")),
			"demo do: short flag -d of --dir clashes with a shared flag",
		},
		"two shares use a name": {
			appSharing(shareStore(), &sealeye.Group{
				Name: "g", Shared: sealeye.Share(func(b *sealeye.Binder, in *Team) { b.Flag(&in.Name, "as", "", "") }),
			}),
			"demo g: flag --as clashes with a shared flag",
		},
		"share uses a built-in name": {
			appSharing(sealeye.Share(func(b *sealeye.Binder, in *Team) { b.Flag(&in.Name, "json", "", "") })),
			"demo: flag --json clashes with a built-in flag",
		},
		"share takes arguments": {
			appSharing(sealeye.Share(func(b *sealeye.Binder, in *Team) { b.Form(sealeye.Arg(&in.Name, "name")) })),
			"demo: shared flags cannot take arguments",
		},
		"unexported embedded struct": {
			appSharing(sealeye.Share(func(b *sealeye.Binder, in *hidden) { b.Flag(&in.DB, "db", "", "") }),
				command("do", func(*sealeye.Binder, *hiddenInput) {})),
			"demo do: cannot fill the embedded sealeye_test.hidden: export it, and embed it without a pointer",
		},
		"embedded pointer": {
			appSharing(shareStore(), command("do", func(*sealeye.Binder, *pointerInput) {})),
			"demo do: embeds *Store; embed Store to receive its shared flags",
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

func TestCheckAcceptsSharedFlags(t *testing.T) {
	t.Parallel()

	for _, err := range sharedApp().Check() {
		t.Error(err)
	}
}

func TestHelpShowsSharedFlagsWhereAccepted(t *testing.T) {
	t.Parallel()

	want := map[string][]string{
		"demo lend":      {"as", "db", "item"},
		"demo count":     {"item"},
		"demo team":      nil,
		"demo team lend": {"as", "db", "item", "team"},
	}

	for _, page := range sharedApp().Pages() {
		names, ok := want[page.Path]
		if !ok {
			continue
		}

		var got []string
		for _, f := range page.Flags {
			got = append(got, f.Name)
		}

		if !slices.Equal(got, names) {
			t.Errorf("%s: got flags %q, want %q", page.Path, got, names)
		}

		delete(want, page.Path)
	}

	if len(want) > 0 {
		t.Errorf("no pages for %v", want)
	}
}

func TestCompletionOffersSharedFlagsWhereAccepted(t *testing.T) {
	t.Parallel()

	builtins := []string{"--help", "--json", "--no-config", "--plain", "--quiet", "--version", "completion", "help"}

	for _, tt := range []struct {
		line string
		want []string
	}{
		{line: "lend --", want: []string{"--as", "--db", "--item"}},
		{line: "count --", want: []string{"--item"}},
		{line: "team lend --", want: []string{"--as", "--db", "--item", "--team"}},
		{line: "--db x lend --", want: []string{"--as", "--item"}},
		{line: "--", want: nil},
		{line: "--db x ", want: []string{"count", "lend", "team"}},
	} {
		got := sealeyetest.Complete(t, sharedApp(), tt.line)

		var values []string
		for _, v := range got.Values {
			if !slices.Contains(builtins, v) {
				values = append(values, v)
			}
		}

		if !slices.Equal(values, tt.want) {
			t.Errorf("%q: got %q, want %q", tt.line, values, tt.want)
		}
	}
}

func TestSharedFlagsLeaveTheDefinitionAlone(t *testing.T) {
	t.Parallel()

	app := sharedApp()

	for _, line := range []string{"--db a lend", "lend --db b --item c", "lend"} {
		t.Run(line, func(t *testing.T) {
			t.Parallel()

			for range 20 {
				in, err := sealeyetest.Parse[lendInput](t, app, line)
				if err != nil {
					t.Fatal(err)
				}

				if line == "lend" && in.Store != (Store{DB: "lib.db"}) {
					t.Fatalf("an earlier run leaked into %+v", in)
				}
			}
		})
	}
}

func TestRootCommandReceivesSharedFlags(t *testing.T) {
	t.Parallel()

	app := &sealeye.App{
		Name:   "demo",
		Config: noFile(),
		Shared: shareStore(),
		Root: command(
			"lend",
			func(b *sealeye.Binder, in *lendInput) { b.Form(sealeye.Arg(&in.Item, "item").Optional()) },
		),
	}

	for line, want := range map[string]lendInput{
		"--db x":      {Store: Store{DB: "x"}},
		"--db x book": {Store: Store{DB: "x"}, Item: "book"},
		"book -d y":   {Store: Store{DB: "y"}, Item: "book"},
	} {
		got, err := resolve[lendInput](t, app, args(line))
		if err != nil {
			t.Fatalf("%q: %v", line, err)
		}

		if got != want {
			t.Errorf("%q: got %+v, want %+v", line, got, want)
		}
	}
}

func TestManPageShowsSharedFlagsWhereAccepted(t *testing.T) {
	t.Parallel()

	got := invoke(t, sharedApp(), args("man")).stdout

	// Each section runs from its heading to the next one.
	section := func(name string) string {
		_, rest, ok := strings.Cut(got, "\n.SS "+name+"\n")
		if !ok {
			t.Fatalf("no section %q in\n%s", name, got)
		}

		text, _, _ := strings.Cut(rest, "\n.S")

		return text
	}

	for name, want := range map[string]bool{"demo lend": true, "demo count": false, "demo team lend": true} {
		if has := strings.Contains(section(name), `\-\-db`); has != want {
			t.Errorf("%s: has --db is %v, want %v\n%s", name, has, want, section(name))
		}
	}

	if !strings.Contains(section("demo team lend"), `\-\-team`) {
		t.Errorf("demo team lend has no --team:\n%s", section("demo team lend"))
	}
}

func TestCompletionNamesCommandsAfterSharedFlagsOfRoot(t *testing.T) {
	t.Parallel()

	app := sharedApp()
	app.Root = command("lend", func(*sealeye.Binder, *lendInput) {})

	got := sealeyetest.Complete(t, app, "--db x ")
	if !slices.Contains(got.Values, "count") {
		t.Errorf("got %q, want the command names", got.Values)
	}
}

type Level struct{ N int }

func TestSharedFlagsHaveRulesAndSuggestions(t *testing.T) {
	t.Parallel()

	type input struct{ Level }

	app := &sealeye.App{
		Name: "demo", Config: noFile(),
		Shared: sealeye.Share(func(b *sealeye.Binder, in *Level) {
			b.Flag(&in.N, "level", "", "", sealeye.Range(1, 3)).
				Suggest(func(context.Context, *sealeye.IO) ([]sealeye.Suggestion, error) {
					return []sealeye.Suggestion{{Value: "1"}, {Value: "2"}}, nil
				})
		}),
		Commands: sealeye.Commands{command("do", func(*sealeye.Binder, *input) {})},
	}

	_, err := app.Resolve(t.Context(), args("--level 9 do"))
	wantProblems(t, err, "--level 9 must be between 1 and 3")

	for _, line := range []string{"--level ", "do --level "} {
		if got := sealeyetest.Complete(t, app, line); !slices.Equal(got.Values, []string{"1", "2"}) {
			t.Errorf("%q: got %q", line, got.Values)
		}
	}
}

func TestCheckReportsSharedStructOutOfScope(t *testing.T) {
	t.Parallel()

	app := &sealeye.App{
		Name: "demo", Config: noFile(),
		Commands: sealeye.Commands{
			command("lend", func(*sealeye.Binder, *teamLendInput) {}),
			&sealeye.Group{Name: "team", Shared: shareTeam()},
		},
	}

	errs := app.Check()
	want := "demo lend: embeds sealeye_test.Team, but neither the app nor a group above shares it"

	if len(errs) != 1 || errs[0].Error() != want {
		t.Errorf("got %v, want %s", errs, want)
	}
}

// resolveLend resolves "demo lend" or "demo team lend", whichever line names.
func resolveLend(t *testing.T, line string) (teamLendInput, error) {
	t.Helper()

	if slices.Contains(strings.Fields(line), "team") {
		return resolve[teamLendInput](t, sharedApp(), args(line))
	}

	in, err := resolve[lendInput](t, sharedApp(), args(line))

	return teamLendInput{Store: in.Store, Item: in.Item}, err
}

func TestCheckAcceptsAnInputThatIsNotAStruct(t *testing.T) {
	t.Parallel()

	app := sharedApp()
	app.Commands = append(app.Commands,
		command("say", func(b *sealeye.Binder, in *string) { b.Form(sealeye.Arg(in, "text")) }))

	for _, err := range app.Check() {
		t.Error(err)
	}

	got, err := resolve[string](t, app, args("say hi"))
	if err != nil || got != "hi" {
		t.Errorf("got %q, %v", got, err)
	}
}
