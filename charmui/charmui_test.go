package charmui_test

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/charmui"
)

const elapsed = 1200 * time.Millisecond

func row(label string, state sealeye.State) sealeye.Row {
	return sealeye.Row{Label: label, State: state, Elapsed: elapsed}
}

func counted(label string, current, total int64) sealeye.Row {
	r := row(label, sealeye.StateRunning)
	r.Current, r.Total = current, total

	return r
}

func detailed(r sealeye.Row, detail string) sealeye.Row {
	r.Detail = detail

	return r
}

func TestFrame(t *testing.T) {
	t.Parallel()

	done := sealeye.StateDone

	for name, tt := range map[string]struct {
		frame sealeye.Frame
		want  string
	}{
		"waiting":      {sealeye.Frame{Rows: []sealeye.Row{row("label", sealeye.StateWaiting)}}, "· label"},
		"running":      {sealeye.Frame{Rows: []sealeye.Row{row("label", sealeye.StateRunning)}}, "⠋ label  1.2s"},
		"with a total": {sealeye.Frame{Rows: []sealeye.Row{counted("label", 4, 10)}}, "⠋ label  ████████░░░░░░░░░░░░  40%  1.2s"},
		"done":         {sealeye.Frame{Rows: []sealeye.Row{row("label", done)}}, "✓ label  1.2s"},
		"failed":       {sealeye.Frame{Rows: []sealeye.Row{row("label", sealeye.StateFailed)}}, "✗ label  1.2s"},
		"detail": {
			sealeye.Frame{Rows: []sealeye.Row{detailed(row("label", done), "3 files")}}, "✓ label  1.2s  3 files",
		},
		"spinner moves": {
			sealeye.Frame{Elapsed: 1100 * time.Millisecond, Rows: []sealeye.Row{row("label", sealeye.StateRunning)}},
			"⠙ label  1.2s",
		},
		"lined up": {
			sealeye.Frame{Hidden: 12, Rows: []sealeye.Row{
				counted("a", 10, 10), detailed(row("bbb", done), "ok"), row("日本", sealeye.StateWaiting),
			}},
			"⠋ a     ████████████████████ 100%  1.2s\n✓ bbb   1.2s  ok\n· 日本\n  and 12 more",
		},
		"nearly finished": {
			sealeye.Frame{Rows: []sealeye.Row{counted("a", 999, 1000)}}, "⠋ a  ███████████████████░  99%  1.2s",
		},
		"no room for the bar": {
			sealeye.Frame{Width: 24, Rows: []sealeye.Row{counted("a label", 4, 10)}}, "⠋ a label  40%  1.2s",
		},
		"no room for the detail": {
			sealeye.Frame{Width: 45, Rows: []sealeye.Row{detailed(counted("x", 4, 10), "a long detail")}},
			"⠋ x  ████████░░░░░░░░░░░░  40%  1.2s  a long…",
		},
		"waiting with a detail": {
			sealeye.Frame{Rows: []sealeye.Row{detailed(row("label", sealeye.StateWaiting), "for the tide")}},
			"· label  for the tide",
		},
		"times of different lengths": {
			sealeye.Frame{Rows: []sealeye.Row{
				detailed(row("a", done), "x"), detailed(sealeye.Row{Label: "b", State: done, Elapsed: 10 * time.Second}, "y"),
			}},
			"✓ a   1.2s  x\n✓ b  10.0s  y",
		},
		"no room for the label": {
			sealeye.Frame{Width: 17, Rows: []sealeye.Row{counted("a label", 4, 10)}}, "⠋ a l…  40%  1.2s",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if tt.frame.Width == 0 {
				tt.frame.Width = 80
			}

			if got := charmui.New().Frame(tt.frame); got != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestElapsed(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		elapsed time.Duration
		want    string
	}{
		{0, "0.0s"},
		{59*time.Second + 990*time.Millisecond, "59.9s"},
		{65 * time.Second, "1m05s"},
		{time.Hour + 2*time.Minute, "1h02m"},
	} {
		r := row("x", sealeye.StateDone)
		r.Elapsed = tt.elapsed

		if got := charmui.New().Frame(sealeye.Frame{Width: 80, Rows: []sealeye.Row{r}}); got != "✓ x  "+tt.want {
			t.Errorf("%v: got %q", tt.elapsed, got)
		}
	}
}

func TestOddTotals(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		current, total int64
		want           string
	}{
		"too much":         {15, 10, "⠋ x  ████████████████████ 100%  1.2s"},
		"unknown":          {5, 0, "⠋ x  1.2s"},
		"negative total":   {5, -1, "⠋ x  1.2s"},
		"negative current": {-5, 10, "⠋ x  ░░░░░░░░░░░░░░░░░░░░   0%  1.2s"},
		"exactly 29%":      {29, 100, "⠋ x  █████░░░░░░░░░░░░░░░  29%  1.2s"},
		"huge":             {1 << 61, 1 << 62, "⠋ x  ██████████░░░░░░░░░░  50%  1.2s"},
	} {
		frame := sealeye.Frame{Width: 80, Rows: []sealeye.Row{counted("x", tt.current, tt.total)}}
		if got := charmui.New().Frame(frame); got != tt.want {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

func TestLinesFit(t *testing.T) {
	t.Parallel()

	labels := []string{strings.Repeat("long ", 30), "日本語のラベル", "two\nlines\r\x1b[2J", "x", ""}

	for width := 1; width <= 100; width++ {
		for _, color := range []bool{false, true} {
			frame := sealeye.Frame{Width: width, Color: color, Hidden: 1234}
			for _, label := range labels {
				frame.Rows = append(frame.Rows, counted(label, 1, 2), detailed(row(label, sealeye.StateDone), label),
					row(label, sealeye.StateWaiting))
			}

			text := charmui.New().Frame(frame)

			lines := strings.Split(text, "\n")
			if len(lines) != len(frame.Rows)+1 {
				t.Fatalf("width %d: %d lines for %d rows", width, len(lines), len(frame.Rows))
			}

			for _, line := range lines {
				if ansi.StringWidth(line) > width || strings.ContainsAny(line, "\r\t") ||
					strings.Contains(code.ReplaceAllString(line, ""), "\x1b") {
					t.Errorf("width %d: %q", width, line)
				}
			}
		}
	}
}

// code matches one escape sequence that only sets styles.
var code = regexp.MustCompile(`\x1b\[([0-9;]*)m`)

func TestColours(t *testing.T) {
	t.Parallel()

	ui := charmui.New()
	frame := sealeye.Frame{Width: 80, Color: true, Hidden: 2, Rows: []sealeye.Row{
		row("a", sealeye.StateWaiting), counted("b", 1, 2), detailed(row("c", sealeye.StateDone), "ok"),
		row("d", sealeye.StateFailed),
	}}
	coloured := ui.Frame(frame)

	frame.Color = false
	if got := ansi.Strip(coloured); got != ui.Frame(frame) {
		t.Errorf("colour changed the text:\n%s", got)
	}

	if got := ui.Style(sealeye.RoleGood, "fine"); !strings.HasPrefix(got, "\x1b[32m") {
		t.Errorf("good is %q", got)
	}

	for _, want := range []string{"\x1b[32m✓", "\x1b[31m✗"} {
		if !strings.Contains(coloured, want) {
			t.Errorf("%q is missing from %q", want, coloured)
		}
	}

	var all strings.Builder

	all.WriteString(coloured)

	for role := sealeye.RoleHeading; role <= sealeye.RoleGood; role++ {
		styled := ui.Style(role, "text  here")
		if ansi.Strip(styled) != "text  here" || styled == "text  here" {
			t.Errorf("role %d: %q", role, styled)
		}

		all.WriteString(styled)
	}

	allowed := regexp.MustCompile(`^(|0|1|2|22|3[0-79]|9[0-7])$`)

	for _, match := range code.FindAllStringSubmatch(all.String(), -1) {
		for number := range strings.SplitSeq(match[1], ";") {
			if !allowed.MatchString(number) {
				t.Errorf("%q is not one of the terminal's own colours", match[0])
			}
		}
	}

	if strings.Contains(code.ReplaceAllString(all.String(), ""), "\x1b") {
		t.Errorf("other escape codes in %q", all.String())
	}
}
