// Package charmui gives a sealeye app its looks: spinners, progress bars and
// colour, styled with Lip Gloss. It uses only the terminal's own 16 colours.
//
//	app := &sealeye.App{Name: "hello", UI: charmui.New()}
package charmui

import (
	"fmt"
	"math/bits"
	"strings"
	"time"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/asphaltbuffet/sealeye"
)

// New returns the default look.
func New() sealeye.UI {
	plain := lipgloss.NewStyle()

	return &look{
		roles: map[sealeye.Role]lipgloss.Style{
			sealeye.RoleHeading: plain.Bold(true),
			sealeye.RoleName:    plain.Foreground(lipgloss.Cyan),
			sealeye.RoleMuted:   plain.Faint(true),
			sealeye.RoleWarning: plain.Foreground(lipgloss.Yellow),
			sealeye.RoleError:   plain.Foreground(lipgloss.Red),
			sealeye.RoleGood:    plain.Foreground(lipgloss.Green),
		},
		faint:  plain.Faint(true),
		active: plain.Foreground(lipgloss.Cyan),
		good:   plain.Foreground(lipgloss.Green),
		bad:    plain.Foreground(lipgloss.Red),
	}
}

type look struct {
	roles                    map[sealeye.Role]lipgloss.Style
	faint, active, good, bad lipgloss.Style
}

func (l *look) Style(role sealeye.Role, text string) string { return l.roles[role].Render(text) }

const (
	spinner      = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"
	spinnerSpeed = 100 * time.Millisecond
	barCells     = 20
	ellipsis     = "…"
	markWidth    = 2 // a mark and a space
	percent      = 100
)

// Frame draws one line for each row: a mark, the label, a bar if the total is
// known, the time and the detail. The detail changes most, so it comes last,
// where it can't push the rest around.
func (l *look) Frame(f sealeye.Frame) string {
	paint := func(style lipgloss.Style, text string) string {
		if !f.Color || text == "" {
			return text
		}

		return style.Render(text)
	}

	longest, clock := 0, 0

	for _, r := range f.Rows {
		longest = max(longest, ansi.StringWidth(clean(r.Label)))

		if r.State != sealeye.StateWaiting {
			clock = max(clock, len(short(r.Elapsed)))
		}
	}

	// Give up the details first, then the bars, then part of the labels.
	withBar := true

	room := f.Width - markWidth - widestEnd(f.Rows, withBar, clock)
	if longest > room {
		withBar = false
		room = f.Width - markWidth - widestEnd(f.Rows, withBar, clock)
	}

	longest = min(longest, max(room, 1))
	lines := make([]string, 0, len(f.Rows)+1)

	for _, r := range f.Rows {
		label := ansi.Truncate(clean(r.Label), longest, ellipsis)
		padding := strings.Repeat(" ", longest-ansi.StringWidth(label))
		bar, rest := end(r, withBar, clock)

		if r.State == sealeye.StateWaiting {
			label = paint(l.faint, label)
		}

		line := l.mark(r.State, f.Elapsed, paint) + " " + label + padding + paint(l.active, bar) + rest
		if r.Detail != "" {
			line += paint(l.faint, "  "+clean(r.Detail))
		}

		lines = append(lines, strings.TrimRight(line, " "))
	}

	if f.Hidden > 0 {
		lines = append(lines, paint(l.faint, fmt.Sprintf("  and %d more", f.Hidden)))
	}

	for i, line := range lines {
		lines[i] = ansi.Truncate(line, f.Width, ellipsis)
	}

	return strings.Join(lines, "\n")
}

func (l *look) mark(state sealeye.State, elapsed time.Duration, paint func(lipgloss.Style, string) string) string {
	switch state {
	case sealeye.StateRunning:
		marks := []rune(spinner)

		return paint(l.active, string(marks[int(elapsed/spinnerSpeed)%len(marks)]))
	case sealeye.StateDone:
		return paint(l.good, "✓")
	case sealeye.StateFailed:
		return paint(l.bad, "✗")
	case sealeye.StateWaiting:
	}

	return paint(l.faint, "·")
}

func widestEnd(rows []sealeye.Row, withBar bool, clock int) int {
	widest := 0

	for _, r := range rows {
		bar, rest := end(r, withBar, clock)
		widest = max(widest, ansi.StringWidth(bar+rest))
	}

	return widest
}

// end returns what follows a row's label: the bar, then the percentage and time.
// clock is the width of the longest time.
func end(r sealeye.Row, withBar bool, clock int) (string, string) {
	if r.State == sealeye.StateWaiting {
		return "", ""
	}

	bar, rest := "", fmt.Sprintf("  %*s", clock, short(r.Elapsed))

	if r.State == sealeye.StateRunning && r.Total > 0 {
		rest = fmt.Sprintf(" %3d%%", share(r, percent)) + rest

		if withBar {
			cells := share(r, barCells)
			bar = "  " + strings.Repeat("█", cells) + strings.Repeat("░", barCells-cells)
		}
	}

	return bar, rest
}

// share returns how much of parts is done, rounded down. The product may need more
// than 64 bits.
//
//nolint:gosec // nothing here is negative or larger than it started
func share(r sealeye.Row, parts int) int {
	current := uint64(min(max(r.Current, 0), r.Total))
	high, low := bits.Mul64(current, uint64(parts))
	done, _ := bits.Div64(high, low, uint64(r.Total))

	return int(done)
}

// short writes a duration in a few characters.
func short(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%.1fs", d.Truncate(spinnerSpeed).Seconds())
	case d < time.Hour:
		return fmt.Sprintf("%dm%02ds", d/time.Minute, d%time.Minute/time.Second)
	default:
		return fmt.Sprintf("%dh%02dm", d/time.Hour, d%time.Hour/time.Minute)
	}
}

// clean keeps a label on one line and stops it from controlling the terminal.
func clean(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}

		return r
	}, text)
}
