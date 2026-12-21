package sealeye

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func TestSplitBash(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		line     string
		words    []string
		quote    rune
		redirect bool
	}{
		{`demo add a`, []string{"demo", "add", "a"}, 0, false},
		{`demo add `, []string{"demo", "add", ""}, 0, false},
		{`demo --site=x a`, []string{"demo", "--site=x", "a"}, 0, false},
		{`demo kelp\ po`, []string{"demo", "kelp po"}, 0, false},
		{`demo "a:b c`, []string{"demo", "a:b c"}, '"', false},
		{`demo north"-p`, []string{"demo", "north-p"}, '"', false},
		{`demo '$(x`, []string{"demo", "$(x"}, '\'', false},
		{`demo 'a\`, []string{"demo", `a\`}, '\'', false},
		{`demo 'it'\''s`, []string{"demo", "it's"}, '\'', false},
		{`demo "a\b\"c" `, []string{"demo", `a\b"c`, ""}, 0, false},
		{`demo '' x`, []string{"demo", "", "x"}, 0, false},
		{``, []string{""}, 0, false},
		{`demo x > f`, []string{"demo", "x"}, 0, true},
		{`demo x >`, []string{"demo", "x"}, 0, true},
		{`demo x 2>>`, []string{"demo", "x"}, 0, true},
		{`demo x<f`, []string{"demo", "x"}, 0, true},
		{`demo > f y`, []string{"demo", "y"}, 0, false},
		{`demo 2>&1 y`, []string{"demo", "y"}, 0, false},
		{`demo x2>"a b" `, []string{"demo", "x2", ""}, 0, false},
		{`demo \> '>' `, []string{"demo", ">", ">", ""}, 0, false},
	} {
		t.Run(tt.line, func(t *testing.T) {
			t.Parallel()

			words, quote, redirect := splitBash(tt.line)
			if !slices.Equal(words, tt.words) || quote != tt.quote || redirect != tt.redirect {
				t.Errorf("got %q, %q, %v", words, quote, redirect)
			}
		})
	}
}

func FuzzSplitBash(f *testing.F) {
	f.Add(`demo --site="a\:b' 2>&1 c`, `a\:b`)

	f.Fuzz(func(t *testing.T, line, typed string) {
		app := siteApp()
		app.Invoke(t.Context(), Invocation{Args: []string{"__complete", "bash", line, typed}})
	})
}

type siteInput struct{ Site, File string }

func siteApp() *App {
	return &App{
		Name: "demo",
		Around: func(context.Context, *IO, func(context.Context) error) error {
			panic("Around was called")
		},
		Commands: Commands{&Command[siteInput, string]{
			Name: "do",
			Input: func(b *Binder, in *siteInput) {
				b.Flag(&in.Site, "site", "", "where: the place").Suggest(
					func(context.Context, *IO) ([]Suggestion, error) {
						return []Suggestion{
							{Value: "north-pier", Help: "the main\tpier:\nbig"},
							{Value: "kelp point", Help: "a bay"},
							{Value: "a:b"}, {Value: "$(touch pwned)"}, {Value: `it's "5`},
						}, nil
					})
				b.Flag(&in.File, "file", "", "").Files()
			},
			Run: func(context.Context, *IO, siteInput) (string, error) { return "", nil },
		}},
	}
}

func TestProtocol(t *testing.T) {
	t.Parallel()

	const flags = "--help:show help\n--json:print the result as JSON\n--plain:turn off animation and colour\n" +
		"--quiet:show less; repeat to show only errors\n--version:show the version\n"

	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"bash", `demo do --site=nor`, "nor"}, ":words\nnorth-pier\n"},
		{[]string{"bash", `demo do --site=nor`, "--site=nor"}, ":words\n--site=north-pier\n"},
		{[]string{"bash", `demo do --site kel`, "kel"}, ":words\nkelp\\ point\n"},
		{[]string{"bash", `demo do --site "kel`, "kel"}, ":words\nkelp point\n"},
		{[]string{"bash", `demo do --site a:`, ""}, ":words\nb\n"},
		{[]string{"bash", `demo do --site \$`, `\$`}, ":words\n\\$\\(touch\\ pwned\\)\n"},
		{[]string{"bash", `demo do --site "\$`, `\$`}, ":words\n\\$(touch pwned)\n"},
		{[]string{"bash", `demo do --site it`, "it"}, ":words\nit\\'s\\ \\\"5\n"},
		{[]string{"bash", `demo do --site 'n`, "n"}, ":words\nnorth-pier\n"},
		{[]string{"bash", `demo do --site 'it`, "it"}, ":words\nit'\\''s \"5\n"},
		{[]string{"bash", `demo do --site "no"rt`, `"no"rt`}, ":words\nnorth-pier\n"},
		{[]string{"bash", `demo do --site no"rt`, "rt"}, ":words\nrth-pier\n"},
		{[]string{"bash", `demo do > x`, "x"}, ":files\n"},
		{[]string{"bash", `demo do > x --site nor`, "nor"}, ":words\nnorth-pier\n"},
		{[]string{"bash", `demo do --file x`, "x"}, ":files\n"},
		{[]string{"bash", `demo`, "demo"}, ":words\n"},
		{[]string{"zsh", "do", "-"}, ":words\n--file\n--site:where: the place\n" + flags},
		{[]string{"zsh", "do", "--site", "a"}, ":words\nnorth-pier:the main pier: big\nkelp point:a bay\na\\:b\n$(touch pwned)\nit's \"5\n"},
		{[]string{"fish", "do", "--site", "k"}, ":words\nnorth-pier\tthe main pier: big\nkelp point\ta bay\na:b\t\n$(touch pwned)\t\nit's \"5\t\n"},
		{[]string{"zsh", "do", "--file", ""}, ":files\n"},
		{[]string{"fish", "do", "--file=x"}, ":files\n"},
		{[]string{"fish", ""}, ":words\ncompletion\tprint a completion script for your shell\ndo\t\nhelp\tshow help for a command\n"},
	} {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			t.Parallel()

			var stdout, stderr strings.Builder

			got := siteApp().Invoke(t.Context(), Invocation{
				Args: append([]string{"__complete"}, tt.args...), Stdout: &stdout, Stderr: &stderr,
			})
			if got.Code != 0 || stdout.String() != tt.want || stderr.String() != "" {
				t.Errorf("code %d, stderr %q\n got %q\nwant %q", got.Code, stderr.String(), stdout.String(), tt.want)
			}
		})
	}
}

func TestProtocolMistakes(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{}, {"tcsh", "x"}, {"fish"}, {"zsh"}, {"bash", "demo x"}} {
		var stdout, stderr strings.Builder

		got := siteApp().Invoke(t.Context(), Invocation{
			Args: append([]string{"__complete"}, args...), Stdout: &stdout, Stderr: &stderr,
		})
		if got.Code != codeUsage || stdout.String() != "" || stderr.String() == "" {
			t.Errorf("%q: code %d, stdout %q, stderr %q", args, got.Code, stdout.String(), stderr.String())
		}
	}
}

func TestProtocolAfterFailure(t *testing.T) {
	t.Parallel()

	var stdout, stderr strings.Builder

	app := puzzleApp(func(_ context.Context, io *IO) ([]Suggestion, error) {
		_, err := io.Source()

		return nil, err
	})

	got := app.Invoke(t.Context(), Invocation{
		Args: []string{"__complete", "fish", "add", "aoc", "--lang", ""}, Stdout: &stdout, Stderr: &stderr,
	})
	if got.Code != 1 || stdout.String() != ":words\n" ||
		!strings.Contains(stderr.String(), "suggesting values for --lang") {
		t.Errorf("code %d, stdout %q, stderr %q", got.Code, stdout.String(), stderr.String())
	}
}
