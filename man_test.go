package sealeye_test

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

func TestManPage(t *testing.T) {
	t.Parallel()

	app := fullApp()
	app.Short, app.Long = "a demonstration", "A demonstration.\n\nIt shows:\n  - this\n  - that\n\nAnd more."
	app.Commands = append(app.Commands, newTestApp().Commands...)

	got := invoke(t, app, args("man"))
	if got.Code != 0 || got.stderr != "" {
		t.Errorf("code %d, stderr %q", got.Code, got.stderr)
	}

	path := filepath.Join("testdata", "man", "demo.1")

	if *update {
		if err := os.WriteFile(path, []byte(got.stdout), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if got.stdout != string(want) {
		t.Errorf("%s differs; run the tests with -update to accept it\n got:\n%s", path, got.stdout)
	}

	lintMan(t, got.stdout)
}

// lintMan checks the page with mandoc, in a subtest so that a skip leaves the rest of the test standing.
func lintMan(t *testing.T, page string) {
	t.Helper()

	t.Run("mandoc", func(t *testing.T) {
		t.Parallel()

		if runtime.GOOS == "windows" {
			t.Skip("mandoc doesn't exist on Windows")
		}

		mandoc := exec.CommandContext(t.Context(), needs(t, "mandoc"), "-T", "lint", "-W", "error")
		mandoc.Stdin = strings.NewReader(page)

		if out, err := mandoc.CombinedOutput(); err != nil {
			t.Errorf("mandoc: %v\n%s", err, out)
		}
	})
}

func TestManEscapes(t *testing.T) {
	t.Parallel()

	app := oneCommand(func(b *sealeye.Binder, in *values) { b.Flag(&in.A, "a", "", ".dotted 'help'\n.next") })
	app.Short = ".short"
	app.Long = ".hidden\n'quoted' C:\\temp --x ~ ^ `\n\n  .kept"

	got := invoke(t, app, args("man")).stdout
	for _, want := range []string{
		"\\&.hidden\n\\(aqquoted\\(aq C:\\etemp \\-\\-x \\(ti \\(ha \\(ga\n",
		"\n.nf\n  .kept\n.fi\n",
		"\n\\&.dotted \\(aqhelp\\(aq\n\\&.next\n",
		"demo \\- .short\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}

	lintMan(t, got)
}

func TestManLeavesOutHidden(t *testing.T) {
	t.Parallel()

	got := invoke(t, fullApp(), args("man")).stdout
	for _, hidden := range []string{"ghost", "secret", "demo man"} {
		if strings.Contains(got, hidden) {
			t.Errorf("%q is in the page", hidden)
		}
	}

	if !strings.Contains(got, "\n.SS demo completion\n") {
		t.Errorf("completion is missing:\n%s", got)
	}
}

func TestManIgnoresQuietAndHelp(t *testing.T) {
	t.Parallel()

	app := newTestApp()
	want := invoke(t, app, args("man")).stdout

	app.Help = func(io.Writer, sealeye.HelpData) error { panic("Help was called") }
	app.Around = func(context.Context, *sealeye.IO, func(context.Context) error) error { panic("Around was called") }
	invoke(t, app, args("man -qq")).want(t, 0, want, "")

	if got := invoke(t, app, args("man --json")); got.Code != 2 {
		t.Errorf("code %d, want 2", got.Code)
	}
}

func TestManOfRootCommand(t *testing.T) {
	t.Parallel()

	app := &sealeye.App{Name: "demo", Short: "a demo", Root: &sealeye.Command[values, string]{
		Examples: []string{"x"},
		Input: func(b *sealeye.Binder, in *values) {
			b.Form(sealeye.Arg(&in.A, "a").Help("a thing"))
			b.Flag(&in.N, "num", "n", "how many")
		},
		Run: func(context.Context, *sealeye.IO, values) (string, error) { return "", nil },
	}}

	got := invoke(t, app, args("man")).stdout
	for _, want := range []string{"\n.SH ARGUMENTS\n", "\n.SH OPTIONS\n", "\n.SH EXAMPLES\n", "\n.SH GLOBAL OPTIONS\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}

	if strings.Contains(got, ".SH COMMANDS") {
		t.Errorf("commands in:\n%s", got)
	}

	lintMan(t, got)
}

func TestManWriteError(t *testing.T) {
	t.Parallel()

	got := newTestApp().Invoke(t.Context(), sealeye.Invocation{Args: []string{"man"}, Stdout: brokenWriter{}})
	if got.Code != 1 {
		t.Errorf("code %d, want 1", got.Code)
	}
}
