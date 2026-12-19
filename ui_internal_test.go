package sealeye

import "testing"

type plainUI struct{}

func (plainUI) Frame(Frame) string               { return "" }
func (plainUI) Style(_ Role, text string) string { return text }

// visualRun is a run where both colour and a live display are allowed.
func visualRun(change func(*App, *Invocation)) *session {
	app := &App{Name: "demo", UI: plainUI{}}
	inv := Invocation{
		Env:  map[string]string{"TERM": "xterm", "NO_COLOR": ""},
		Size: func() (int, int) { return 80, 24 }, StdoutTTY: true, StderrTTY: true,
	}

	if change != nil {
		change(app, &inv)
	}

	s := app.newSession(inv)
	s.parse()

	return s
}

func TestWhenColourAndLiveDisplayAreAllowed(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		change                  func(*App, *Invocation)
		stdout, stderr, display bool
	}{
		"everything":      {nil, true, true, true},
		"no UI":           {func(a *App, _ *Invocation) { a.UI = nil }, false, false, false},
		"no size":         {func(_ *App, inv *Invocation) { inv.Size = nil }, false, false, false},
		"--plain":         {func(_ *App, inv *Invocation) { inv.Args = []string{"--plain"} }, false, false, false},
		"NO_COLOR":        {func(_ *App, inv *Invocation) { inv.Env["NO_COLOR"] = "1" }, false, false, true},
		"dumb terminal":   {func(_ *App, inv *Invocation) { inv.Env["TERM"] = "dumb" }, false, false, false},
		"stdout is piped": {func(_ *App, inv *Invocation) { inv.StdoutTTY = false }, false, true, true},
		"stderr is piped": {func(_ *App, inv *Invocation) { inv.StderrTTY = false }, true, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			s := visualRun(tt.change)

			if got := s.color(s.inv.StdoutTTY); got != tt.stdout {
				t.Errorf("colour on stdout: %v", got)
			}

			if got := s.color(s.inv.StderrTTY); got != tt.stderr {
				t.Errorf("colour on stderr: %v", got)
			}

			if got := s.live(); got != tt.display {
				t.Errorf("live display: %v", got)
			}
		})
	}
}

func TestAbandonedDisplayIsNeverDrawnAgain(t *testing.T) {
	t.Parallel()

	d := visualRun(nil).display
	d.abandon()

	if d.mu.TryLock() {
		t.Error("another goroutine could still draw")
	}
}
