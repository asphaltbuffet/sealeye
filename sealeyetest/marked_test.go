package sealeyetest_test

import (
	"context"
	"io"
	"testing"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/charmui"
	"github.com/asphaltbuffet/sealeye/sealeyetest"
)

type catch struct{}

func (catch) WriteText(w io.Writer) error {
	paint := sealeye.Paint(w)
	table := sealeye.NewTable(w, "FISH", "STATE")
	table.Row("cod", paint(sealeye.RoleGood, "fresh"))
	table.Row(paint(sealeye.RoleError, "herring"), "old")

	return table.Flush()
}

func catchApp(ui sealeye.UI) *sealeye.App {
	return &sealeye.App{Name: "demo", UI: ui, Commands: sealeye.Commands{&sealeye.Command[sealeye.None, catch]{
		Name: "catch", Short: "list the catch",
		Run: func(_ context.Context, io *sealeye.IO, _ sealeye.None) (catch, error) {
			io.Warn("slippery")

			return catch{}, nil
		},
	}}}
}

// The marks don't count for the columns: without them, the table lines up.
func TestMarked(t *testing.T) {
	t.Parallel()

	const (
		plain  = "FISH     STATE\ncod      fresh\nherring  old\n"
		marked = "«heading:FISH»     «heading:STATE»\ncod      «good:fresh»\n«error:herring»  old\n"
	)

	app := catchApp(charmui.New())

	for name, tt := range map[string]struct {
		app  *sealeye.App
		opts []sealeyetest.Option
		want string
	}{
		"marked":     {app, []sealeyetest.Option{sealeyetest.Marked()}, marked},
		"not marked": {app, nil, plain},
		"NO_COLOR":   {app, []sealeyetest.Option{sealeyetest.Marked(), sealeyetest.Env("NO_COLOR", "1")}, plain},
		"no UI":      {catchApp(nil), []sealeyetest.Option{sealeyetest.Marked()}, plain},
	} {
		got := sealeyetest.Run(t, tt.app, "catch", tt.opts...)
		if got.Stdout != tt.want || got.Stderr != "warning: slippery\n" {
			t.Errorf("%s: got %q and %q", name, got.Stdout, got.Stderr)
		}
	}
}

func TestMarkedWithTerminal(t *testing.T) {
	t.Parallel()

	wantFailure(t, record(t, func(t testing.TB) {
		sealeyetest.Run(t, catchApp(charmui.New()), "catch", sealeyetest.Marked(), sealeyetest.Terminal())
	}), "Marked", "Terminal")
}
