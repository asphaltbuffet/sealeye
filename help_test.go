package sealeye_test

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/asphaltbuffet/sealeye"
)

var update = flag.Bool("update", false, "rewrite the files in testdata/help")

func golden(t *testing.T, name, got string) {
	t.Helper()

	path := filepath.Join("testdata", "help", name+".txt")

	if *update {
		if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if got != string(want) {
		t.Errorf("%s differs; run the tests with -update to accept it\n got:\n%s\nwant:\n%s", path, got, want)
	}
}

type fullInput struct {
	Dir     string
	Files   []string
	Count   int
	Lang    string
	Tags    []string
	Timeout time.Duration
	Verbose int
	Secret  string
}

func fullApp() *sealeye.App {
	app := appOf(&sealeye.Command[fullInput, sealeye.None]{
		Name: "full", Aliases: []string{"f"}, Short: "do it", Deprecated: "use other",
		Long:     "Do everything.\n\nIt takes two lines to say so.\n",
		Examples: []string{"full a", "full a b"},
		Input: func(b *sealeye.Binder, in *fullInput) {
			in.Count, in.Lang, in.Tags = 10, "go", []string{"a", "b"}
			b.Form(sealeye.Arg(&in.Dir, "dir").Help("where to look"), sealeye.Args(&in.Files, "file").Optional())
			b.Count(&in.Verbose, "verbose", "v", "say more")
			b.Flag(&in.Count, "count", "", "how many")
			b.Flag(&in.Lang, "lang", "", "language", sealeye.OneOf("go", "py"))
			b.Flag(&in.Tags, "tag", "", "tags").Env("DEMO_TAG", "TAG")
			b.Flag(&in.Timeout, "timeout", "", "").Required()
			b.Flag(&in.Secret, "secret", "", "a secret flag").Hidden()
		},
		Run: func(context.Context, *sealeye.IO, fullInput) (sealeye.None, error) { return sealeye.None{}, nil },
	}, &sealeye.Command[sealeye.None, sealeye.None]{Name: "ghost", Hidden: true, Run: runNone})
	countingConfig(app, nil, nil)

	return app
}

func TestHelpLayout(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		app  *sealeye.App
		line string
	}{
		"app":     {newTestApp(), "--help"},
		"group":   {newTestApp(), "add --help"},
		"command": {newTestApp(), "add aoc --help"},
		"full":    {fullApp(), "full --help"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := invoke(t, tt.app, args(tt.line))
			if got.Code != 0 || got.stderr != "" {
				t.Errorf("code %d, stderr %q", got.Code, got.stderr)
			}

			golden(t, name, got.stdout)
		})
	}
}

func TestWaysToAskForHelp(t *testing.T) {
	t.Parallel()

	for line, page := range map[string]string{
		"":                            "app",
		"-h":                          "app",
		"help":                        "app",
		"-q":                          "app",
		"nope --help":                 "app",
		"--nope x --help":             "app",
		"add":                         "group",
		"help add":                    "group",
		"add nope -h":                 "group",
		"help add aoc":                "command",
		"add aoc -h":                  "command",
		"--help add aoc":              "command",
		"add aoc 2014 99 --help":      "command",
		"add aoc --nope --help":       "command",
		"add aoc --lang --help":       "command",
		"add aoc u -qq --json --help": "command",
	} {
		t.Run(line, func(t *testing.T) {
			t.Parallel()

			got := invoke(t, newTestApp(), args(line))
			if got.Code != 0 || got.stderr != "" {
				t.Errorf("code %d, stderr %q", got.Code, got.stderr)
			}

			golden(t, page, got.stdout)
		})
	}
}

func TestHelpForUnknownCommand(t *testing.T) {
	t.Parallel()

	got := invoke(t, newTestApp(), args("help nope"))
	if got.Code != 2 || !strings.Contains(got.stderr, `unknown command "nope" for "demo"`) {
		t.Errorf("code %d\n%s", got.Code, got.stderr)
	}
}

func TestHelpNeverOpensConfig(t *testing.T) {
	t.Parallel()

	app := newTestApp()
	opened := countingConfig(app, mapSource{}, nil)

	for _, line := range []string{"add aoc --help", "help add aoc", "add", "-c x add aoc u -h"} {
		if got := invoke(t, app, args(line)); got.Code != 0 {
			t.Errorf("%s: %s", line, got.stderr)
		}
	}

	if len(*opened) != 0 {
		t.Errorf("opened %q", *opened)
	}
}

func TestHelpLeavesThingsOut(t *testing.T) {
	t.Parallel()

	app := fullApp()

	if out := invoke(t, app, args("--help")).stdout; strings.Contains(out, "ghost") {
		t.Errorf("hidden command shown:\n%s", out)
	}

	cmd := newAoC()
	cmd.NoConfig = true
	app = appOf(cmd)
	countingConfig(app, nil, nil)

	if out := invoke(t, app, args("aoc --help")).stdout; strings.Contains(out, "config-file") {
		t.Errorf("config flag shown:\n%s", out)
	}
}

func TestRootCommandHelp(t *testing.T) {
	t.Parallel()

	app := newTestApp()
	app.Root = doCommand(func(b *sealeye.Binder, in *values) { b.Form(sealeye.Arg(&in.A, "dir")) })

	out := invoke(t, app, args("--help")).stdout
	for _, want := range []string{
		"a demonstration\n\nUsage:\n  demo <dir> [flags]\n  demo <command> [flags]\n",
		"Available Commands:\n  add ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
}

func TestCustomHelp(t *testing.T) {
	t.Parallel()

	app := newTestApp()
	app.Help = func(w io.Writer, d sealeye.HelpData) error {
		_, err := fmt.Fprintf(w, "%s|%s|%s|%d flags", d.Path, d.Usage, d.Examples[0], len(d.Flags))

		return err
	}

	invoke(t, app, args("add aoc --help")).want(t, 0,
		"demo add aoc|demo add aoc (<url> | <year> <day>) [flags]|demo add aoc 2015 1 --lang go|2 flags", "")
}

func TestHelpThatCannotBeWritten(t *testing.T) {
	t.Parallel()

	got := newTestApp().Invoke(t.Context(), sealeye.Invocation{Stdout: brokenWriter{}})
	if got.Code != 1 || got.Err == nil {
		t.Errorf("got %+v", got)
	}
}
