package sealeye_test

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

// recorder is an output that can be read while something writes to it.
type recorder struct {
	mu     sync.Mutex
	buf    bytes.Buffer
	writes int
}

func (r *recorder) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.writes++

	return r.buf.Write(p)
}

func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.writes
}

func (r *recorder) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.buf.String()
}

var escape = regexp.MustCompile(`^\x1b\[([?0-9;]*)([A-Za-z])`)

// screen returns what a terminal shows after output, including lines that
// scrolled off the top. It is testWidth columns wide and knows only the codes that
// a display may use. Erasing the rest of the screen (J) isn't one of them: tmux
// copies the screen to its history when that happens in the top left corner.
func screen(t *testing.T, output string, height int) []string {
	t.Helper()

	lines := [][]rune{nil}
	row, col := 0, 0

	for output != "" {
		if code := escape.FindStringSubmatch(output); code != nil {
			output = output[len(code[0]):]

			switch code[2] {
			case "m": // colour
			case "h", "l": // see cursorHidden
				if code[1] != "?25" {
					t.Errorf("unexpected code %q", code[0])
				}
			case "A":
				n, _ := strconv.Atoi(code[1])
				row = max(row-max(n, 1), len(lines)-height, 0) // the cursor can't leave the screen
			case "K":
				lines[row] = lines[row][:min(col, len(lines[row]))]
			default:
				t.Errorf("unexpected code %q", code[0])

				return nil
			}

			continue
		}

		r := []rune(output)[0]
		output = output[len(string(r)):]

		switch {
		case r == '\r':
			col = 0
		case r == '\n':
			row, col = row+1, 0
			if row == len(lines) {
				lines = append(lines, nil)
			}
		case r < ' ':
			t.Errorf("unexpected character %q", r)

			return nil
		default:
			if col == testWidth { // a full line wraps when the next character comes
				row, col = row+1, 0
				if row == len(lines) {
					lines = append(lines, nil)
				}
			}

			for len(lines[row]) <= col {
				lines[row] = append(lines[row], ' ')
			}

			lines[row][col] = r
			col++
		}
	}

	shown := make([]string, len(lines))
	for i, line := range lines {
		shown[i] = string(line)
	}

	for len(shown) > 0 && shown[len(shown)-1] == "" {
		shown = shown[:len(shown)-1]
	}

	return shown
}

// cursorHidden reports whether output leaves the terminal without a cursor.
func cursorHidden(output string) bool {
	return strings.LastIndex(output, "\x1b[?25l") > strings.LastIndex(output, "\x1b[?25h")
}

func wantScreen(t *testing.T, out *recorder, height int, want ...string) {
	t.Helper()

	if got := screen(t, out.String(), height); !slices.Equal(got, want) {
		t.Errorf("the screen shows\n%q, want\n%q", got, want)
	}
}

// rowUI draws each row as "label state current/total".
type rowUI struct{ seen func(sealeye.Frame) }

func (u rowUI) Frame(f sealeye.Frame) string {
	if u.seen != nil {
		u.seen(f)
	}

	states := []string{"waiting", "running", "done", "failed"}
	lines := make([]string, len(f.Rows), len(f.Rows)+1)

	for i, r := range f.Rows {
		lines[i] = fmt.Sprintf("%s %s %d/%d", r.Label, states[r.State], r.Current, r.Total)
	}

	if f.Hidden > 0 {
		lines = append(lines, fmt.Sprintf("+%d", f.Hidden))
	}

	return strings.Join(lines, "\n")
}

func (rowUI) Style(_ sealeye.Role, text string) string { return text }

const (
	testHeight = 10
	testWidth  = 60
)

// liveRun runs a handler whose stdout and stderr are the same terminal.
func liveRun(
	t *testing.T, ui sealeye.UI, work func(ctx context.Context, io *sealeye.IO, out *recorder) error,
) (sealeye.Outcome, *recorder) {
	t.Helper()

	return liveRunWith(t, ui, work, func(*sealeye.Invocation) {})
}

func liveRunWith(
	t *testing.T, ui sealeye.UI, work func(ctx context.Context, io *sealeye.IO, out *recorder) error,
	change func(*sealeye.Invocation),
) (sealeye.Outcome, *recorder) {
	t.Helper()

	out := new(recorder)
	app := handlerApp(func(ctx context.Context, io *sealeye.IO) (string, error) { return "", work(ctx, io, out) })
	app.UI = ui

	inv := onTerminal(args("do"))
	inv.Stdout, inv.Stderr = out, out
	inv.Size = func() (int, int) { return testWidth, testHeight }
	change(&inv)

	return app.Invoke(t.Context(), inv), out
}
