package sealeye

import (
	"bytes"
	"cmp"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"
	"time"
)

// HelpData is the content of one help page. [App.Help] receives it.
type HelpData struct {
	Path       string // such as "demo add aoc"
	Short      string
	Long       string
	Usage      string // one line, or two if the app has both a root command and subcommands
	Deprecated string
	Aliases    []string
	Examples   []string // complete command lines, including the app's name
	Hidden     bool     // the command is left out of lists

	// Sorted by name, without hidden ones.
	Commands, Args, Flags, GlobalFlags []HelpEntry
}

// HelpEntry describes one command, argument or flag.
type HelpEntry struct {
	Name     string // without dashes
	Short    string // a flag's one-character name
	Type     string // a flag's value, such as "string"; empty if it takes none
	Help     string
	Default  string
	Required bool
	Choices  []string
	Env      []string
}

// WriteHelp writes the default help page, without colour.
func WriteHelp(w io.Writer, d HelpData) error { return writePage(w, d, unstyled) }

func writePage(w io.Writer, d HelpData, style func(Role, string) string) error {
	p := &helpPage{style: style}

	p.text(cmp.Or(d.Long, d.Short))

	if d.Deprecated != "" {
		p.text("Deprecated: " + d.Deprecated)
	}

	p.section("Usage", strings.Split(d.Usage, "\n"))

	if len(d.Aliases) > 0 {
		name := d.Path[strings.LastIndex(d.Path, " ")+1:]
		p.section("Aliases", []string{strings.Join(append([]string{name}, d.Aliases...), ", ")})
	}

	p.section("Examples", d.Examples)
	p.section("Available Commands", p.rows(d.Commands, HelpEntry.plainName, 0))

	if slices.ContainsFunc(d.Args, func(e HelpEntry) bool { return e.Help != "" }) {
		p.section("Arguments", p.rows(d.Args, HelpEntry.plainName, 0))
	}

	width := 0
	for _, e := range slices.Concat(d.Flags, d.GlobalFlags) {
		width = max(width, e.flagName().width())
	}

	p.section("Flags", p.rows(d.Flags, HelpEntry.flagName, width))
	p.section("Global Flags", p.rows(d.GlobalFlags, HelpEntry.flagName, width))

	_, err := w.Write(p.out.Bytes())

	return err
}

// helpPage joins blocks of text with a blank line between them.
type helpPage struct {
	out   bytes.Buffer
	style func(Role, string) string
}

func (p *helpPage) text(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}

	if p.out.Len() > 0 {
		p.out.WriteByte('\n')
	}

	p.out.WriteString(text + "\n")
}

func (p *helpPage) section(title string, lines []string) {
	if len(lines) > 0 {
		p.text(p.style(RoleHeading, title+":") + "\n  " + strings.Join(lines, "\n  "))
	}
}

// entryName is an entry's name in three parts. Only the middle one is styled.
type entryName struct{ indent, name, value string }

func (n entryName) width() int { return len(n.indent + n.name + n.value) }

// rows lines up names and their help text in two columns. Widths are measured
// before styling, which adds characters that don't show.
func (p *helpPage) rows(entries []HelpEntry, name func(HelpEntry) entryName, width int) []string {
	for _, e := range entries {
		width = max(width, name(e).width())
	}

	lines := make([]string, len(entries))

	for i, e := range entries {
		n := name(e)
		padding := strings.Repeat(" ", width-n.width())
		line := n.indent + p.style(RoleName, n.name) + n.value + padding + "   " + p.details(e)
		lines[i] = strings.TrimRight(line, " ")
	}

	return lines
}

func (e HelpEntry) plainName() entryName { return entryName{name: e.Name} }

func (e HelpEntry) flagName() entryName {
	n := entryName{indent: "    ", name: "--" + e.Name}
	if e.Short != "" {
		n = entryName{name: "-" + e.Short + ", --" + e.Name}
	}

	if e.Type != "" {
		n.value = " " + e.Type
	}

	return n
}

func (p *helpPage) details(e HelpEntry) string {
	var parts []string

	if e.Help != "" {
		parts = append(parts, e.Help)
	}

	if len(e.Choices) > 0 {
		parts = append(parts, p.style(RoleMuted, "("+strings.Join(e.Choices, ", ")+")"))
	}

	if e.Required {
		parts = append(parts, "(required)")
	}

	if e.Default != "" {
		parts = append(parts, p.style(RoleMuted, "(default "+e.Default+")"))
	}

	if len(e.Env) > 0 {
		parts = append(parts, p.style(RoleMuted, "[$"+strings.Join(e.Env, ", $")+"]"))
	}

	return strings.Join(parts, " ")
}

// wantsHelp reports whether to show help instead of running a command.
func (s *session) wantsHelp() bool {
	clean := len(s.parser.problems)+len(s.globalProblems) == 0

	return s.globals.help || clean && (s.wantHelp || s.call == nil)
}

func (s *session) writeHelp(w io.Writer) error {
	write := s.app.Help
	if write == nil {
		write = func(w io.Writer, d HelpData) error { return writePage(w, d, s.styler(s.inv.StdoutTTY)) }
	}

	if err := write(w, s.helpData()); err != nil {
		return fmt.Errorf("writing help: %w", err)
	}

	return nil
}

func (s *session) helpData() HelpData {
	d := HelpData{
		Path: s.path, Short: s.info.short, Long: s.info.long, Usage: s.usage(),
		Deprecated: s.info.deprecated, Aliases: s.info.aliases, Commands: commandEntries(s.info.children),
	}

	if s.call != nil {
		for _, f := range s.call.binder.forms {
			for _, a := range f {
				d.Args = append(d.Args, HelpEntry{
					Name: strings.Trim(a.usage(), "[]"), Help: a.help, Default: a.def, Choices: a.choices,
				})
			}
		}

		d.Flags = flagEntries(s.call.binder.flags)
	}

	// The root command's page is also the app's page.
	if s.call != nil && s.atTop() {
		d.Short, d.Long = cmp.Or(s.app.Short, d.Short), cmp.Or(s.app.Long, d.Long)
		d.Commands = commandEntries(s.app.Commands)

		if len(d.Commands) > 0 {
			d.Usage += "\n" + s.path + " <command> [flags]"
		}
	}

	for _, example := range s.info.examples {
		d.Examples = append(d.Examples, s.app.Name+" "+example)
	}

	var builtin []*FlagSpec

	for _, f := range s.globals.binder.flags {
		if f == s.globals.jsonFlag && s.info.noResult || f == s.globals.configFlag && s.info.noConfig {
			continue
		}

		builtin = append(builtin, f)
	}

	d.GlobalFlags = flagEntries(builtin)
	for i := range d.GlobalFlags {
		d.GlobalFlags[i].Env = nil // listing these on every page would be noise
	}

	return d
}

func commandEntries(nodes []Node) []HelpEntry {
	var entries []HelpEntry

	for _, node := range nodes {
		if info := node.describe(); !info.hidden {
			entries = append(entries, HelpEntry{Name: info.name, Help: info.short})
		}
	}

	return sortEntries(entries)
}

func flagEntries(flags []*FlagSpec) []HelpEntry {
	var entries []HelpEntry

	for _, f := range flags {
		if f.hidden {
			continue
		}

		e := HelpEntry{
			Name: f.name, Short: f.short, Help: f.help, Default: f.def,
			Required: f.required, Choices: f.choices, Env: f.env,
		}
		if !f.count && !f.isBool() {
			e.Type = typeName(f.target.Type())
		}

		entries = append(entries, e)
	}

	return sortEntries(entries)
}

func sortEntries(entries []HelpEntry) []HelpEntry {
	slices.SortFunc(entries, func(a, b HelpEntry) int { return cmp.Compare(a.Name, b.Name) })

	return entries
}

// typeName is the placeholder for a flag's value.
func typeName(t reflect.Type) string {
	switch {
	case t == reflect.TypeFor[time.Duration]():
		return "duration"
	case unmarshals(t):
		return "value"
	case t.Kind() == reflect.Pointer:
		return typeName(t.Elem())
	case t.Kind() == reflect.Slice:
		return typeName(t.Elem()) + "s"
	default:
		return strings.TrimRight(t.Kind().String(), "0123456789")
	}
}

// Pages returns the help page of the app and of every command and group in it,
// hidden ones included. Use it to write documentation.
func (a *App) Pages() []HelpData {
	s := a.newSession(Invocation{})
	if a.Root != nil {
		s.enter(a.Name, a.Root.describe())
	}

	return append([]HelpData{s.helpData()}, a.pagesUnder(a.Name, a.Commands, false)...)
}

func (a *App) pagesUnder(path string, nodes []Node, hidden bool) []HelpData {
	var pages []HelpData

	for _, node := range nodes {
		info := node.describe()
		s := a.newSession(Invocation{})
		s.enter(path+" "+info.name, info)

		page := s.helpData()
		page.Hidden = hidden || info.hidden
		pages = append(append(pages, page), a.pagesUnder(page.Path, info.children, page.Hidden)...)
	}

	return pages
}
