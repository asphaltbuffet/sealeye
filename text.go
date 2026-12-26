package sealeye

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"
)

// styledWriter is what WriteText receives. It knows how text may look where it
// ends up.
type styledWriter struct {
	io.Writer

	color bool
	style func(Role, string) string
}

// Paint returns a function that styles text for w in the app's own look, for use
// in a result's WriteText method:
//
//	paint := sealeye.Paint(w)
//	fmt.Fprintln(w, paint(sealeye.RoleGood, "passed"))
//
// The text stays plain if the run may not use colour. w must be the writer that
// WriteText received: for any other writer, even one that wraps it, the text
// stays plain too.
func Paint(w io.Writer) func(role Role, text string) string {
	if r, ok := w.(*styledWriter); ok {
		return r.style
	}

	return unstyled
}

// ColorAllowed reports whether text written to w may have colour. It is for a
// result that does its own styling. As with [Paint], w must be the writer that
// WriteText received.
func ColorAllowed(w io.Writer) bool {
	r, ok := w.(*styledWriter)

	return ok && r.color
}

// warningLine is how every warning looks, from [IO.Warn] or in a result.
func warningLine(paint func(Role, string) string, text string) string {
	return paint(RoleWarning, "warning:") + " " + text + "\n"
}

// WriteWarning prints a warning that is part of a result, as [IO.Warn] prints
// one. The text is printed as it is: it is not a format. As with [Paint], the
// line has the app's look only if w is the writer that WriteText received.
func WriteWarning(w io.Writer, text string) error {
	_, err := io.WriteString(w, warningLine(Paint(w), text))

	return err
}

// Warnings are what a command found out that the user should notice, and that a
// script needs too. Make them a named field of the result, and print them in its
// WriteText method:
//
//	Warnings sealeye.Warnings `json:"warnings"`
//
// Don't embed the type: the result would then encode as the list alone. For a
// warning about the run itself, use [IO.Warn].
type Warnings []string

// Print prints each warning with [WriteWarning].
func (ws Warnings) Print(w io.Writer) error {
	for _, text := range ws {
		if err := WriteWarning(w, text); err != nil {
			return err
		}
	}

	return nil
}

// MarshalJSON encodes no warnings as an empty list, never as null.
func (ws Warnings) MarshalJSON() ([]byte, error) {
	if ws == nil {
		ws = Warnings{}
	}

	var out bytes.Buffer

	// json.Marshal would escape <, > and &, which a result doesn't.
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	err := enc.Encode([]string(ws))

	return out.Bytes(), err
}

// Table prints cells in columns. Unlike [text/tabwriter], it lines up cells that
// were styled, because it doesn't count escape codes. It counts any other
// character as one column.
type Table struct {
	w    io.Writer
	rows [][]string
}

// NewTable returns a table that prints to w. The header is styled as a heading if
// w allows it, and may be left out.
func NewTable(w io.Writer, header ...string) *Table {
	t := &Table{w: w}

	if len(header) > 0 {
		paint := Paint(w)
		cells := make([]string, len(header))

		for i, cell := range header {
			cells[i] = paint(RoleHeading, cell)
		}

		t.Row(cells...)
	}

	return t
}

// Row adds a row. Rows may differ in length. Line breaks and tabs in a cell
// become spaces.
func (t *Table) Row(cells ...string) {
	row := make([]string, len(cells))
	for i, cell := range cells {
		row[i] = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\t", " ").Replace(cell)
	}

	t.rows = append(t.rows, row)
}

// Flush prints the rows added since the last Flush.
func (t *Table) Flush() error {
	const gap = 2

	var widths []int

	for _, row := range t.rows {
		for i, cell := range row {
			if i == len(widths) {
				widths = append(widths, 0)
			}

			widths[i] = max(widths[i], columns(cell))
		}
	}

	var out strings.Builder

	for _, row := range t.rows {
		var line strings.Builder

		for i, cell := range row {
			line.WriteString(cell + strings.Repeat(" ", widths[i]-columns(cell)+gap))
		}

		out.WriteString(strings.TrimRight(line.String(), " ") + "\n")
	}

	t.rows = nil

	_, err := io.WriteString(t.w, out.String())

	return err
}

// escapeCode matches the codes for styles and links.
var escapeCode = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)

// columns returns how wide text is on a terminal, without its escape codes.
func columns(text string) int {
	return utf8.RuneCountInString(escapeCode.ReplaceAllString(text, ""))
}
