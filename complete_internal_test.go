package sealeye

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

type puzzleInput struct {
	URL, Lang, Out, Secret string
	Year, Day, Verbose     int
	Tags                   []string
	Force                  bool
}

func puzzleCommand(suggest SuggestFunc) *Command[puzzleInput, string] {
	return &Command[puzzleInput, string]{
		Name: "aoc",
		Input: func(b *Binder, in *puzzleInput) {
			b.Form(Arg(&in.URL, "url"))
			b.Form(Arg(&in.Year, "year"), Arg(&in.Day, "day").Suggest(
				func(context.Context, *IO) ([]Suggestion, error) {
					if in.Year == 2015 {
						return []Suggestion{{Value: "25"}}, nil
					}

					return []Suggestion{{Value: "12"}}, nil
				}))

			lang := b.Flag(&in.Lang, "lang", "l", "language\tto use\nand more", OneOf("go", "py"))
			if suggest != nil {
				lang.Suggest(suggest)
			}

			b.Flag(&in.Out, "out", "", "").Files()
			b.Flag(&in.Tags, "tag", "", "")
			b.Flag(&in.Secret, "secret", "", "").Hidden()
			b.Count(&in.Verbose, "verbose", "v", "")
			b.Flag(&in.Force, "force", "", "")
		},
		Run: func(context.Context, *IO, puzzleInput) (string, error) { return "", nil },
	}
}

func emptyCommand(name string) *Command[None, None] {
	return &Command[None, None]{
		Name: name, Run: func(context.Context, *IO, None) (None, error) { return None{}, nil },
	}
}

func puzzleApp(suggest SuggestFunc) *App {
	ghost, old := emptyCommand("ghost"), emptyCommand("old")
	ghost.Hidden, old.Deprecated = true, "use add"

	return &App{
		Name: "demo",
		Config: &Config{Flag: "config-file", Open: func(string, func(string) (string, bool)) (Source, error) {
			return nil, errors.New("config was opened")
		}},
		Commands: Commands{
			ghost,
			old,
			&Group{Name: "add", Short: "add it", Aliases: []string{"a"}, Commands: Commands{puzzleCommand(suggest)}},
		},
	}
}

func completeWords(t *testing.T, app *App, words ...string) (completion, string, error) {
	t.Helper()

	for _, err := range app.Check() {
		t.Fatal(err)
	}

	var stdout strings.Builder

	s := app.newSession(Invocation{Stdout: &stdout})
	got, err := s.complete(t.Context(), s.newIO(), words)

	return got, stdout.String(), err
}

func wantValues(t *testing.T, got completion, files bool, want ...string) {
	t.Helper()

	values := make([]string, len(got.candidates))
	for i, c := range got.candidates {
		values[i] = c.value
	}

	if !slices.Equal(values, want) || got.files != files {
		t.Errorf("got %q, files %v; want %q, files %v", values, got.files, want, files)
	}
}

func TestComplete(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		words []string
		want  []string
		files bool
	}{
		{words: []string{""}, want: []string{"add", "completion", "help"}},
		{words: []string{"add", ""}, want: []string{"aoc"}},
		{words: []string{"a", ""}, want: []string{"aoc"}},
		{words: []string{"help", ""}, want: []string{"add", "completion"}},
		{words: []string{"help", "add", ""}, want: []string{"aoc"}},
		{words: []string{"help", "add", "aoc", ""}},
		{words: []string{"nope", ""}},
		{words: []string{"--nope", ""}},
		{words: []string{"add", "aoc", "--lang", ""}, want: []string{"go", "py"}},
		{words: []string{"add", "aoc", "-l", ""}, want: []string{"go", "py"}},
		{words: []string{"add", "aoc", "--lang=g"}, want: []string{"--lang=go", "--lang=py"}},
		{words: []string{"add", "aoc", "--force="}, want: []string{"--force=true", "--force=false"}},
		{words: []string{"add", "aoc", "--nope="}},
		{words: []string{"add", "aoc", "--out", ""}, files: true},
		{words: []string{"add", "aoc", "--out=x"}, files: true},
		{words: []string{"--config-file", ""}, files: true},
		{words: []string{"add", "aoc", "2015", ""}, want: []string{"25"}},
		{words: []string{"add", "aoc", "2016", ""}, want: []string{"12"}},
		{words: []string{"add", "aoc", "--", "--l"}},
		{words: []string{"--", ""}},
		{
			words: []string{"add", "aoc", "--lang", "go", "--tag", "x", "-v", "--force", "-"},
			want: []string{
				"--out", "--tag", "--verbose",
				"--config-file", "--help", "--json", "--no-config", "--plain", "--quiet", "--version",
			},
		},
	} {
		t.Run(strings.Join(tt.words, " "), func(t *testing.T) {
			t.Parallel()

			got, _, err := completeWords(t, puzzleApp(nil), tt.words...)
			if err != nil {
				t.Fatal(err)
			}

			wantValues(t, got, tt.files, tt.want...)
		})
	}
}

func TestCompleteHelpIsOneLine(t *testing.T) {
	t.Parallel()

	got, _, err := completeWords(t, puzzleApp(nil), "add", "aoc", "--l")
	if err != nil || len(got.candidates) == 0 {
		t.Fatalf("got %+v, %v", got, err)
	}

	for _, c := range got.candidates {
		if c.value == "--lang" && c.help != "language to use" {
			t.Errorf("got %q", c.help)
		}
	}
}

type rootInput struct {
	Colour string
	Loud   bool
}

func TestCompleteRoot(t *testing.T) {
	t.Parallel()

	newApp := func() *App {
		return &App{
			Name: "demo", Commands: Commands{emptyCommand("list")},
			Root: &Command[rootInput, string]{
				Input: func(b *Binder, in *rootInput) {
					b.Form(Arg(&in.Colour, "colour", OneOf("red", "blue")))
					b.Flag(&in.Loud, "loud", "", "")
				},
				Run: func(context.Context, *IO, rootInput) (string, error) { return "", nil },
			},
		}
	}

	got, _, _ := completeWords(t, newApp(), "")
	wantValues(t, got, false, "completion", "list", "help", "red", "blue")

	got, _, _ = completeWords(t, newApp(), "--plain", "")
	wantValues(t, got, false, "completion", "list", "help", "red", "blue")

	got, _, _ = completeWords(t, newApp(), "--loud", "")
	wantValues(t, got, false, "red", "blue")

	got, _, _ = completeWords(t, newApp(), "--", "")
	wantValues(t, got, false, "red", "blue")
}

func TestCompleteOffersFlagsWhenNothingElseFits(t *testing.T) {
	t.Parallel()

	app := puzzleApp(nil)
	node := emptyCommand("plain")
	node.NoConfig = true
	app.Commands = append(app.Commands, node)

	// A command without a result has no --json, and one without config no --config-file.
	got, _, _ := completeWords(t, app, "plain", "")
	wantValues(t, got, false, "--help", "--plain", "--quiet", "--version")

	got, _, _ = completeWords(t, app, "plain", "x")
	wantValues(t, got, false)

	got, _, _ = completeWords(t, app, "plain", "--", "")
	wantValues(t, got, false)
}

func TestCompleteWithoutHelp(t *testing.T) {
	t.Parallel()

	app := puzzleApp(nil)
	app.Builtins = &Builtins{}

	got, _, _ := completeWords(t, app, "")
	wantValues(t, got, false, "add")
}

func TestSuggest(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		suggest SuggestFunc
		want    []string
		err     string
	}{
		"wins over choices": {
			func(_ context.Context, io *IO) ([]Suggestion, error) {
				fmt.Fprintln(io.Out, "noise")

				return []Suggestion{{Value: "a"}, {Value: "b\nc"}, {Value: "d\te"}, {Value: "f"}}, nil
			}, []string{"a", "f"}, "",
		},
		"fails": {
			func(context.Context, *IO) ([]Suggestion, error) {
				return []Suggestion{{Value: "x"}}, errors.New("boom")
			},
			nil, "suggesting values for --lang: boom",
		},
		"prompts": {
			func(ctx context.Context, io *IO) ([]Suggestion, error) {
				_, err := io.Confirm(ctx, "Sure?", "yes")

				return nil, err
			}, nil, "suggesting values for --lang: ",
		},
		"reads config": {
			func(_ context.Context, io *IO) ([]Suggestion, error) {
				_, err := io.Source()

				return nil, err
			}, nil, "config was opened",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, stdout, err := completeWords(t, puzzleApp(tt.suggest), "add", "aoc", "--lang", "")
			wantValues(t, got, false, tt.want...)

			if stdout != "" {
				t.Errorf("stdout is %q", stdout)
			}

			if (err == nil) != (tt.err == "") || err != nil && !strings.Contains(err.Error(), tt.err) {
				t.Errorf("got the error %v, want %q", err, tt.err)
			}
		})
	}
}

func TestSuggestHelp(t *testing.T) {
	t.Parallel()

	app := puzzleApp(func(context.Context, *IO) ([]Suggestion, error) {
		return []Suggestion{
			{Value: "go", Help: "the \tGo\r\nlanguage"},
			{Value: "py"},
		}, nil
	})

	got, _, err := completeWords(t, app, "add", "aoc", "--lang", "")
	if err != nil {
		t.Fatal(err)
	}

	want := []candidate{{value: "go", help: "the Go language"}, {value: "py"}}
	if !slices.Equal(got.candidates, want) {
		t.Errorf("got %q, want %q", got.candidates, want)
	}
}

func TestCompleteRootFiles(t *testing.T) {
	t.Parallel()

	newApp := func(commands ...CommandOrGroup) *App {
		return &App{Name: "demo", Commands: commands, Root: &Command[rootInput, string]{
			Input: func(b *Binder, in *rootInput) { b.Form(Arg(&in.Colour, "file").Files()) },
			Run:   func(context.Context, *IO, rootInput) (string, error) { return "", nil },
		}}
	}

	for _, word := range []string{"", "f", "h"} {
		got, _, _ := completeWords(t, newApp(), word)
		wantValues(t, got, true)
	}

	got, _, _ := completeWords(t, newApp(emptyCommand("list")), "f")
	wantValues(t, got, true)

	got, _, _ = completeWords(t, newApp(emptyCommand("list")), "l")
	wantValues(t, got, false, "completion", "list", "help")

	got, _, _ = completeWords(t, newApp(emptyCommand("list")), "")
	wantValues(t, got, false, "completion", "list", "help")
}

func TestCompleteOffersNegativeForm(t *testing.T) {
	t.Parallel()

	app := &App{Name: "demo", Commands: Commands{&Command[struct{ Color bool }, string]{
		Name: "do",
		Input: func(b *Binder, in *struct{ Color bool }) {
			b.Flag(&in.Color, "color", "", "colour the result").Negatable()
		},
		Run: func(context.Context, *IO, struct{ Color bool }) (string, error) { return "", nil },
	}}}

	for _, tt := range []struct {
		words []string
		want  []string
	}{
		{words: []string{"do", "--c"}, want: []string{"--color", "--no-color", "--help", "--json", "--plain", "--quiet", "--version"}},
		{words: []string{"do", "--no-color", "--"}, want: []string{"--help", "--json", "--plain", "--quiet", "--version"}},
		{words: []string{"do", "--no-color="}},
	} {
		t.Run(strings.Join(tt.words, " "), func(t *testing.T) {
			t.Parallel()

			got, _, err := completeWords(t, app, tt.words...)
			if err != nil {
				t.Fatal(err)
			}

			wantValues(t, got, false, tt.want...)
		})
	}
}
