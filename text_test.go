package sealeye_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

// styledResult says what its writer allows, and paints a word.
type styledResult struct{}

func (styledResult) WriteText(w io.Writer) error {
	_, err := fmt.Fprintln(w, sealeye.Paint(w)(sealeye.RoleGood, "fine"), sealeye.ColorAllowed(w))

	return err
}

// codeUI styles with an escape code, as a real look does.
type codeUI struct{ markUI }

func (codeUI) Style(_ sealeye.Role, text string) string { return "\x1b[1;32m" + text + "\x1b[0m" }

func TestResultsArePaintedWhereColourIsAllowed(t *testing.T) {
	t.Parallel()

	const painted, plain = "\x1b[1;32mfine\x1b[0m true\n", "fine false\n"

	for name, tt := range map[string]struct {
		line   string
		change func(*sealeye.App, *sealeye.Invocation)
		want   string
	}{
		"terminal": {"do", func(*sealeye.App, *sealeye.Invocation) {}, painted},
		"pipe":     {"do", func(_ *sealeye.App, inv *sealeye.Invocation) { inv.StdoutTTY = false }, plain},
		"only stderr is piped": {
			"do", func(_ *sealeye.App, inv *sealeye.Invocation) { inv.StderrTTY = false }, painted,
		},
		"--plain":  {"do --plain", func(*sealeye.App, *sealeye.Invocation) {}, plain},
		"--json":   {"do --json", func(*sealeye.App, *sealeye.Invocation) {}, "{}\n"},
		"NO_COLOR": {"do", func(_ *sealeye.App, inv *sealeye.Invocation) { inv.Env = map[string]string{"NO_COLOR": "1"} }, plain},
		"no UI":    {"do", func(app *sealeye.App, _ *sealeye.Invocation) { app.UI = nil }, plain},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			app := appOf(&sealeye.Command[sealeye.None, styledResult]{
				Name: "do",
				Run:  func(context.Context, *sealeye.IO, sealeye.None) (styledResult, error) { return styledResult{}, nil },
			})
			app.UI = codeUI{}

			inv := onTerminal(args(tt.line))
			tt.change(app, &inv)

			if got := invoke(t, app, inv); got.stdout != tt.want {
				t.Errorf("got %q, want %q", got.stdout, tt.want)
			}
		})
	}
}

func TestOtherWritersArePlain(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	if err := (styledResult{}).WriteText(&out); err != nil || out.String() != "fine false\n" {
		t.Errorf("got %q, %v", out.String(), err)
	}
}

func TestTable(t *testing.T) {
	t.Parallel()

	green := func(text string) string { return codeUI{}.Style(sealeye.RoleGood, text) }

	for name, tt := range map[string]struct {
		header []string
		rows   [][]string
		want   string
	}{
		"lines up":   {[]string{"A", "LONG", "C"}, [][]string{{"aaa", "b", "c"}}, "A    LONG  C\naaa  b     c\n"},
		"no header":  {nil, [][]string{{"a", "b"}, {"aaa", "b"}}, "a    b\naaa  b\n"},
		"nothing":    {nil, nil, ""},
		"no rows":    {[]string{"A", "B"}, nil, "A  B\n"},
		"not ASCII":  {nil, [][]string{{"é", "1"}, {"ab", "2"}}, "é   1\nab  2\n"},
		"uneven":     {nil, [][]string{{"a"}, {"aa", "b", "c"}, {"a", "", ""}, {}}, "a\naa  b  c\na\n\n"},
		"colour":     {nil, [][]string{{green("a"), "1"}, {"aaa", "2"}}, green("a") + "    1\naaa  2\n"},
		"a link":     {nil, [][]string{{"\x1b]8;;http://x\x1b\\a\x1b]8;;\x1b\\", "1"}, {"aa", "2"}}, "\x1b]8;;http://x\x1b\\a\x1b]8;;\x1b\\   1\naa  2\n"},
		"many lines": {nil, [][]string{{"a\nb\tc\r\nd", "1"}}, "a b c d  1\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer

			table := sealeye.NewTable(&out, tt.header...)
			for _, row := range tt.rows {
				table.Row(row...)
			}

			if err := table.Flush(); err != nil || out.String() != tt.want {
				t.Errorf("got %v\n%q, want\n%q", err, out.String(), tt.want)
			}
		})
	}
}

func TestTableReportsAFailedWrite(t *testing.T) {
	t.Parallel()

	table := sealeye.NewTable(brokenWriter{}, "A")
	if err := table.Flush(); err == nil {
		t.Error("no error")
	}
}

// tableResult is a table whose header is styled by the app's look.
type tableResult struct{}

func (tableResult) WriteText(w io.Writer) error {
	table := sealeye.NewTable(w, "A", "B")
	table.Row("long", "b")

	return errors.Join(table.Flush(), table.Flush()) // the second has nothing left to print
}

func TestTableHeaderIsPainted(t *testing.T) {
	t.Parallel()

	app := appOf(&sealeye.Command[sealeye.None, tableResult]{
		Name: "do",
		Run:  func(context.Context, *sealeye.IO, sealeye.None) (tableResult, error) { return tableResult{}, nil },
	})
	app.UI = codeUI{}

	want := strings.ReplaceAll("<A>     <B>\nlong  b\n", "<", "\x1b[1;32m")
	want = strings.ReplaceAll(want, ">", "\x1b[0m")

	if got := invoke(t, app, onTerminal(args("do"))); got.stdout != want {
		t.Errorf("got %q, want %q", got.stdout, want)
	}
}
