package sealeye_test

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

// markUI shows styles as marks, such as "«name:add»".
type markUI struct{}

func (markUI) Frame(sealeye.Frame) string { return "" }

func (markUI) Style(role sealeye.Role, text string) string {
	names := map[sealeye.Role]string{
		sealeye.RoleHeading: "heading", sealeye.RoleName: "name", sealeye.RoleMuted: "muted",
		sealeye.RoleWarning: "warning", sealeye.RoleError: "error", sealeye.RoleGood: "good",
	}

	return "«" + names[role] + ":" + text + "»"
}

var marks = regexp.MustCompile(`«(?:heading|name|muted|warning|error):([^«»]*)»`)

// onTerminal makes a run one that may use colour and a live display.
func onTerminal(inv sealeye.Invocation) sealeye.Invocation {
	inv.StdinTTY, inv.StdoutTTY, inv.StderrTTY = true, true, true
	inv.Size = func() (int, int) { return 80, 24 }

	return inv
}

func TestHelpIsStyled(t *testing.T) {
	t.Parallel()

	app := fullApp()
	app.UI = markUI{}

	got := invoke(t, app, onTerminal(args("full --help"))).stdout
	golden(t, "full", marks.ReplaceAllString(got, "$1"))

	for _, want := range []string{
		"«heading:Flags:»\n", "«name:--lang»", "«name:-v, --verbose»", "«name:<dir>»",
		"«muted:(go, py)»", "«muted:(default go)»", "«muted:[$DEMO_TAG, $TAG]»",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%s is missing from:\n%s", want, got)
		}
	}

	var plain strings.Builder
	if err := sealeye.WriteHelp(&plain, app.Pages()[1]); err != nil || marks.MatchString(plain.String()) {
		t.Errorf("WriteHelp should be plain: %v\n%s", err, plain.String())
	}

	app = newTestApp()
	app.UI = markUI{}

	if got = invoke(t, app, onTerminal(args("--help"))).stdout; !strings.Contains(got, "  «name:add»          add an") {
		t.Errorf("command names are not styled:\n%s", got)
	}
}

func TestMessagesAreStyled(t *testing.T) {
	t.Parallel()

	app := handlerApp(func(_ context.Context, io *sealeye.IO) (string, error) {
		io.Warn("careful")

		return "result", sealeye.KeepResult(errors.New("boom"))
	})
	app.UI = markUI{}

	for line, want := range map[string]struct{ stdout, stderr string }{
		"do":     {"result\n", "«warning:warning:» careful\n«error:demo:» boom\n"},
		"do a":   {"", "«error:demo do:» unexpected argument \"a\"\nUsage: demo do [flags]\nRun 'demo do --help' for more.\n"},
		"do -qq": {"", "«error:demo:» boom\n"},
		"do --json": {
			"\"result\"\n", "«warning:warning:» careful\n" + `{"error":{"code":1,"message":"boom"}}` + "\n",
		},
		"do --plain": {"result\n", "warning: careful\ndemo: boom\n"},
	} {
		got := invoke(t, app, onTerminal(args(line)))
		if got.stdout != want.stdout || got.stderr != want.stderr {
			t.Errorf("%s:\n%s%s", line, got.stdout, got.stderr)
		}
	}
}
