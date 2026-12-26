package sealeye_test

import (
	"context"
	"io"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

// noted is a result that carries warnings.
type noted struct {
	Warnings sealeye.Warnings `json:"warnings"`
}

func (n noted) WriteText(w io.Writer) error { return n.Warnings.Print(w) }

func notedApp(run func(*sealeye.IO) noted) *sealeye.App {
	return &sealeye.App{
		Name: "demo",
		Commands: sealeye.Commands{&sealeye.Command[sealeye.None, noted]{
			Name:  "do",
			Short: "do it",
			Run: func(_ context.Context, io *sealeye.IO, _ sealeye.None) (noted, error) {
				return run(io), nil
			},
		}},
	}
}

func TestResultWarningLooksLikeWarn(t *testing.T) {
	t.Parallel()

	app := notedApp(func(io *sealeye.IO) noted {
		io.Warn("%s", "100% full")

		return noted{Warnings: sealeye.Warnings{"100% full"}}
	})
	app.UI = markUI{}

	for name, tt := range map[string]struct {
		inv  sealeye.Invocation
		want string
	}{
		"plain":    {args("do"), "warning: 100% full\n"},
		"terminal": {onTerminal(args("do")), "«warning:warning:» 100% full\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := invoke(t, app, tt.inv)
			if got.stdout != tt.want || got.stderr != tt.want {
				t.Errorf("stdout %q\nstderr %q\nwant both %q", got.stdout, got.stderr, tt.want)
			}
		})
	}
}

func TestWarningWriteErrors(t *testing.T) {
	t.Parallel()

	r, w := io.Pipe()
	r.Close()

	if err := sealeye.WriteWarning(w, "careful"); err == nil {
		t.Error("WriteWarning lost the write error")
	}

	if err := (sealeye.Warnings{"careful"}).Print(w); err == nil {
		t.Error("Print lost the write error")
	}

	if err := (sealeye.Warnings{}).Print(w); err != nil {
		t.Errorf("Print with no warnings should write nothing: %v", err)
	}
}

func TestResultWarningsFollowTheResult(t *testing.T) {
	t.Parallel()

	two := notedApp(func(*sealeye.IO) noted { return noted{Warnings: sealeye.Warnings{"<a> & b", "second"}} })
	none := notedApp(func(*sealeye.IO) noted { return noted{} })
	empty := notedApp(func(*sealeye.IO) noted { return noted{Warnings: sealeye.Warnings{}} })

	const (
		text = "warning: <a> & b\nwarning: second\n"
		data = "{\n  \"warnings\": [\n    \"<a> & b\",\n    \"second\"\n  ]\n}\n"
		bare = "{\n  \"warnings\": []\n}\n"
	)

	for name, tt := range map[string]struct {
		app  *sealeye.App
		line string
		want string
	}{
		"text":       {two, "do", text},
		"-q":         {two, "do -q", text},
		"-qq":        {two, "do -qq", ""},
		"json -qq":   {two, "do --json -qq", data},
		"nil text":   {none, "do", ""},
		"nil json":   {none, "do --json", bare},
		"empty json": {empty, "do --json", bare},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := invoke(t, tt.app, args(tt.line)); got.stdout != tt.want || got.stderr != "" {
				t.Errorf("stdout %q, stderr %q, want stdout %q", got.stdout, got.stderr, tt.want)
			}
		})
	}
}
