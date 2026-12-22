package sealeye_test

import (
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

type naming struct{ Format, Other string }

func namingApp(decorate func(*sealeye.FlagSpec) *sealeye.FlagSpec) *sealeye.App {
	return oneCommand(func(b *sealeye.Binder, in *naming) {
		decorate(b.Flag(&in.Format, "format", "f", "output format").Env("DEMO_FORMAT").Config("format"))
		b.Flag(&in.Other, "other", "", "")
	})
}

func TestFlagAliasFillsTheSameField(t *testing.T) {
	t.Parallel()

	app := namingApp(func(f *sealeye.FlagSpec) *sealeye.FlagSpec { return f.Alias("colour") })

	got, err := app.Resolve(t.Context(), args("do --colour red"))
	if err != nil {
		t.Fatal(err)
	}

	if in := got.(naming); in.Format != "red" {
		t.Errorf("Format = %q, want red", in.Format)
	}
}

func TestFlagWarnings(t *testing.T) {
	t.Parallel()

	deprecated := namingApp(func(f *sealeye.FlagSpec) *sealeye.FlagSpec { return f.Deprecated("use --other") })
	renamed := namingApp(func(f *sealeye.FlagSpec) *sealeye.FlagSpec { return f.Renamed("style") })

	tests := map[string]struct {
		app    *sealeye.App
		inv    sealeye.Invocation
		stderr string
	}{
		"deprecated": {
			deprecated,
			args("do --format x"),
			"warning: flag --format is deprecated: use --other\n",
		},
		"deprecated, short name": {deprecated, args("do -f x"), "warning: flag --format is deprecated: use --other\n"},
		"deprecated, used twice": {
			deprecated,
			args("do --format x --format y"),
			"warning: flag --format is deprecated: use --other\n",
		},
		"deprecated, quiet":  {deprecated, args("do -qq --format x"), ""},
		"deprecated, unused": {deprecated, args("do"), ""},
		"deprecated, from env": {
			deprecated, sealeye.Invocation{Args: []string{"do"}, Env: map[string]string{"DEMO_FORMAT": "x"}}, "",
		},
		"renamed":        {renamed, args("do --style x"), "warning: flag --style is now --format\n"},
		"renamed, quiet": {renamed, args("do -qq --style x"), ""},
		"current name":   {renamed, args("do --format x"), ""},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			stdout := "done\n"
			if strings.Contains(strings.Join(tt.inv.Args, " "), "-qq") {
				stdout = ""
			}

			invoke(t, tt.app, tt.inv).want(t, 0, stdout, tt.stderr)
		})
	}
}

func TestFlagProblemsNameTheFlagAsTyped(t *testing.T) {
	t.Parallel()

	app := oneCommand(func(b *sealeye.Binder, in *struct{ N int }) {
		b.Flag(&in.N, "count", "", "").Alias("number").Renamed("num")
	})

	for _, name := range []string{"count", "number", "num"} {
		_, err := app.Resolve(t.Context(), args("do --"+name+" x"))
		wantProblems(t, err, "--"+name+` "x" is not a whole number`)
	}

	_, err := app.Resolve(t.Context(), args("do --number"))
	wantProblems(t, err, "--number needs a value")
}

func TestCheckReportsFlagNameProblems(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		app  *sealeye.App
		want string
	}{
		"alias of another flag": {
			oneCommand(func(b *sealeye.Binder, in *values) {
				b.Flag(&in.A, "lang", "", "").Alias("language")
				b.Flag(&in.B, "language", "", "")
			}),
			"demo do: flag --language is declared twice",
		},
		"alias of the flag itself": {
			oneCommand(func(b *sealeye.Binder, in *values) { b.Flag(&in.A, "lang", "", "").Alias("lang") }),
			"demo do: flag --lang is declared twice",
		},
		"old name of another flag": {
			oneCommand(func(b *sealeye.Binder, in *values) {
				b.Flag(&in.A, "lang", "", "").Renamed("tongue")
				b.Flag(&in.B, "tongue", "", "")
			}),
			"demo do: flag --tongue is declared twice",
		},
		"alias of a built-in flag": {
			oneCommand(func(b *sealeye.Binder, in *values) { b.Flag(&in.A, "lang", "", "").Alias("json") }),
			"demo do: flag --json clashes with a built-in flag",
		},
		"empty alias": {
			oneCommand(func(b *sealeye.Binder, in *values) { b.Flag(&in.A, "lang", "", "").Alias("") }),
			"demo do: flag --lang has an empty alias",
		},
		"unknown together flag": {
			oneCommand(func(b *sealeye.Binder, in *values) {
				b.Flag(&in.A, "a", "", "")
				b.Together("a", "z")
			}),
			"demo do: Together names unknown flag --z",
		},
		"unknown at-least-one flag": {
			oneCommand(func(b *sealeye.Binder, in *values) {
				b.Flag(&in.A, "a", "", "")
				b.AtLeastOne("a", "z")
			}),
			"demo do: AtLeastOne names unknown flag --z",
		},
		"one flag together": {
			oneCommand(func(b *sealeye.Binder, in *values) {
				b.Flag(&in.A, "a", "", "")
				b.Together("a")
			}),
			"demo do: Together needs at least two flags",
		},
		"one flag at least": {
			oneCommand(func(b *sealeye.Binder, in *values) {
				b.Flag(&in.A, "a", "", "")
				b.AtLeastOne("a")
			}),
			"demo do: AtLeastOne needs at least two flags",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			errs := tt.app.Check()
			if len(errs) != 1 || errs[0].Error() != tt.want {
				t.Errorf("\n got %v\nwant %s", errs, tt.want)
			}
		})
	}
}

func TestExclusiveTreatsNamesAsOneFlag(t *testing.T) {
	t.Parallel()

	app := oneCommand(func(b *sealeye.Binder, in *struct{ A, B string }) {
		b.Flag(&in.A, "a", "", "").Alias("alpha")
		b.Flag(&in.B, "b", "", "")
		b.Exclusive("a", "b")
	})

	_, err := app.Resolve(t.Context(), args("do --alpha x --a y --b z"))
	wantProblems(t, err, "--a and --b cannot be used together")
}

type relation struct{ User, Password, File, URL string }

func relationApp(def string) *sealeye.App {
	return oneCommand(func(b *sealeye.Binder, in *relation) {
		in.Password = def
		b.Flag(&in.User, "user", "", "")
		b.Flag(&in.Password, "password", "", "").Env("DEMO_PASSWORD").Config("password")
		b.Flag(&in.File, "file", "", "")
		b.Flag(&in.URL, "url", "", "").Env("DEMO_URL")
		b.Together("user", "password")
		b.AtLeastOne("file", "url")
	})
}

func TestFlagRelationships(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		def  string
		inv  sealeye.Invocation
		want []string // problems; none if the command line is accepted
	}{
		"all given": {"", args("do --user u --password p --file f"), nil},
		"only user": {
			"",
			args("do --user u --url x"),
			[]string{"--user and --password must be used together"},
		},
		"only password": {
			"",
			args("do --password p --url x"),
			[]string{"--user and --password must be used together"},
		},
		"neither of together":  {"", args("do --file f"), nil},
		"none of at least one": {"", args("do"), []string{"at least one of --file and --url is required"}},
		"both problems": {
			"", args("do --user u"),
			[]string{"--user and --password must be used together", "at least one of --file and --url is required"},
		},
		"environment counts for together": {
			"",
			sealeye.Invocation{
				Args: []string{"do", "--user", "u", "--file", "f"},
				Env:  map[string]string{"DEMO_PASSWORD": "p"},
			},
			nil,
		},
		"environment counts for at least one": {
			"", sealeye.Invocation{Args: []string{"do"}, Env: map[string]string{"DEMO_URL": "x"}}, nil,
		},
		"a default does not count": {
			"p",
			args("do --user u --file f"),
			[]string{"--user and --password must be used together"},
		},
		"a default is not a use": {"p", args("do --file f"), nil},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := relationApp(tt.def).Resolve(t.Context(), tt.inv)
			if tt.want == nil {
				if err != nil {
					t.Fatal(err)
				}

				return
			}

			wantProblems(t, err, tt.want...)
		})
	}
}

func TestFlagRelationshipsReadConfig(t *testing.T) {
	t.Parallel()

	app := relationApp("")
	app.Config = &sealeye.Config{Open: func(string, func(string) (string, bool)) (sealeye.Source, error) {
		return mapSource{"password": {"p"}}, nil
	}}

	if _, err := app.Resolve(t.Context(), args("do --user u --file f")); err != nil {
		t.Error(err)
	}

	_, err := app.Resolve(t.Context(), args("do --file f"))
	if err == nil {
		t.Error("a password alone from config should still need a user")
	}
}

func TestHelpDataCarriesFlagNamesAndRelationships(t *testing.T) {
	t.Parallel()

	app := fullApp()

	var got sealeye.HelpData

	app.Help = func(_ io.Writer, d sealeye.HelpData) error {
		got = d

		return nil
	}

	invoke(t, app, args("full --help"))

	byName := map[string]sealeye.HelpEntry{}
	for _, e := range got.Flags {
		byName[e.Name] = e
	}

	if want := []string{"fmt"}; !slices.Equal(byName["format"].Aliases, want) {
		t.Errorf("aliases = %q, want %q", byName["format"].Aliases, want)
	}

	if want := "use --format"; byName["old"].Deprecated != want {
		t.Errorf("deprecated = %q, want %q", byName["old"].Deprecated, want)
	}

	for _, e := range got.Flags {
		if e.Name == "look" || slices.Contains(e.Aliases, "look") {
			t.Errorf("an old name shows in help: %+v", e)
		}
	}

	// The hidden --secret leaves the exclusive set with two flags.
	if want := [][]string{{"format", "style"}}; !slices.EqualFunc(got.Exclusive, want, slices.Equal) {
		t.Errorf("exclusive = %q, want %q", got.Exclusive, want)
	}

	if want := [][]string{{"user", "password"}}; !slices.EqualFunc(got.Together, want, slices.Equal) {
		t.Errorf("together = %q, want %q", got.Together, want)
	}

	if want := [][]string{{"file", "url"}}; !slices.EqualFunc(got.AtLeastOne, want, slices.Equal) {
		t.Errorf("at least one = %q, want %q", got.AtLeastOne, want)
	}
}

func TestRenamedNegatableFlagWarnsInItsNegativeForm(t *testing.T) {
	t.Parallel()

	app := oneCommand(func(b *sealeye.Binder, in *struct{ Header bool }) {
		b.Flag(&in.Header, "header", "", "").Negatable().Renamed("titles")
	})

	invoke(t, app, args("do --no-titles")).want(t, 0, "done\n", "warning: flag --titles is now --header\n")
}

func TestCheckReportsAliasClashingWithANegativeForm(t *testing.T) {
	t.Parallel()

	tests := map[string]*sealeye.App{
		"alias of another flag": oneCommand(func(b *sealeye.Binder, in *values) {
			b.Flag(&in.Bools[0], "header", "", "").Negatable()
			b.Flag(&in.A, "other", "", "").Alias("no-header")
		}),
		"alias of a negatable flag": oneCommand(func(b *sealeye.Binder, in *values) {
			b.Flag(&in.Bools[0], "header", "", "").Negatable().Alias("titles")
			b.Flag(&in.A, "no-titles", "", "")
		}),
	}

	for name, app := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			errs := app.Check()
			if len(errs) != 1 || !strings.Contains(errs[0].Error(), "clashes with the negative form of") {
				t.Errorf("got %v", errs)
			}
		})
	}
}
