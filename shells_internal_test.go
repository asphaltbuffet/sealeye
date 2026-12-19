package sealeye

import (
	"context"
	"slices"
	"strings"
	"testing"
)

const bashBreaks = " \t\n\"'><=;|&(:"

func TestSplitBash(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		line  string
		words []string
		head  string
		quote rune
	}{
		{`demo add a`, []string{"demo", "add", "a"}, "", 0},
		{`demo add `, []string{"demo", "add", ""}, "", 0},
		{`demo --site=nor`, []string{"demo", "--site=nor"}, "--site=", 0},
		{`demo --site=`, []string{"demo", "--site="}, "--site=", 0},
		{`demo --site=x a`, []string{"demo", "--site=x", "a"}, "", 0},
		{`demo a:b`, []string{"demo", "a:b"}, "a:", 0},
		{`demo kelp\ po`, []string{"demo", "kelp po"}, "", 0},
		{`demo "a:b c`, []string{"demo", "a:b c"}, "", '"'},
		{`demo --site="a:b`, []string{"demo", "--site=a:b"}, "--site=", '"'},
		{`demo '$(x`, []string{"demo", "$(x"}, "", '\''},
		{`demo 'a\`, []string{"demo", `a\`}, "", '\''},
		{`demo "a\b\"c" `, []string{"demo", `a\b"c`, ""}, "", 0},
		{`demo '' x`, []string{"demo", "", "x"}, "", 0},
		{``, []string{""}, "", 0},
	} {
		t.Run(tt.line, func(t *testing.T) {
			t.Parallel()

			words, head, quote := splitBash(tt.line, bashBreaks)
			if !slices.Equal(words, tt.words) || head != tt.head || quote != tt.quote {
				t.Errorf("got %q, %q, %q", words, head, quote)
			}
		})
	}
}

func FuzzSplitBash(f *testing.F) {
	f.Add(`demo --site="a\:b' c`, bashBreaks)

	f.Fuzz(func(t *testing.T, line, breaks string) {
		words, head, _ := splitBash(line, breaks)
		if !strings.HasPrefix(words[len(words)-1], head) {
			t.Errorf("%q doesn't start with %q", words[len(words)-1], head)
		}
	})
}

type siteInput struct{ Site, File string }

func siteApp() *App {
	return &App{
		Name: "demo",
		Around: func(context.Context, *IO, func(context.Context) error) error {
			panic("Around was called")
		},
		Commands: []Node{&Command[siteInput, string]{
			Name: "do",
			Input: func(b *Binder, in *siteInput) {
				b.Flag(&in.Site, "site", "", "where: the place").Suggest(
					func(context.Context, *IO) ([]string, error) {
						return []string{"north-pier", "kelp point", "a:b", "$(touch pwned)", `it's "5`}, nil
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
		{[]string{"bash", `demo do --site=nor`, bashBreaks}, ":words\nnorth-pier\n"},
		{[]string{"bash", `demo do --site=nor`, " "}, ":words\n--site=north-pier\n"},
		{[]string{"bash", `demo do --site kel`, bashBreaks}, ":words\nkelp\\ point\n"},
		{[]string{"bash", `demo do --site "kel`, bashBreaks}, ":words\nkelp point\n"},
		{[]string{"bash", `demo do --site a:`, bashBreaks}, ":words\nb\n"},
		{[]string{"bash", `demo do --site \$`, bashBreaks}, ":words\n\\$\\(touch\\ pwned\\)\n"},
		{[]string{"bash", `demo do --site "\$`, bashBreaks}, ":words\n\\$(touch pwned)\n"},
		{[]string{"bash", `demo do --site it`, bashBreaks}, ":words\nit\\'s\\ \\\"5\n"},
		{[]string{"bash", `demo do --site 'n`, bashBreaks}, ":words\nnorth-pier\n"},
		{[]string{"bash", `demo do --file x`, bashBreaks}, ":files\n"},
		{[]string{"bash", `demo`, bashBreaks}, ":words\n"},
		{[]string{"zsh", "do", "-"}, ":words\n--file\n--site:where: the place\n" + flags},
		{[]string{"zsh", "do", "--site", "a"}, ":words\nnorth-pier\nkelp point\na\\:b\n$(touch pwned)\nit's \"5\n"},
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

	app := puzzleApp(func(_ context.Context, io *IO) ([]string, error) {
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
