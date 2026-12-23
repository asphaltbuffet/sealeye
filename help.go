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
	"unicode/utf8"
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

	// Sorted by name, without hidden ones. Commands holds those outside a section.
	Commands, Args, Flags, GlobalFlags []HelpEntry

	// Sets of flag names, without dashes and without hidden flags. Each set has two
	// or more. Exclusive flags can't be used together, Together flags are all
	// used or none is, and AtLeastOne needs one or more.
	Exclusive, Together, AtLeastOne [][]string

	// Sections are in the order they were declared, without those whose commands
	// are all hidden.
	Sections []HelpSection
}

// HelpSection is a titled list of commands in help. See [Section].
type HelpSection struct {
	Title    string
	Commands []HelpEntry // sorted by name, without hidden ones
}

// HelpEntry describes one command, argument or flag.
type HelpEntry struct {
	Name       string // without dashes
	Short      string // a flag's one-character name
	Type       string // a flag's value, such as "string"; empty if it takes none
	Help       string
	Default    string
	Required   bool
	Choices    []string
	Env        []string
	Negatable  bool     // a flag that --no-name turns off
	Aliases    []string // other long names of a flag
	Deprecated string   // for a deprecated flag, what to use instead
	IsDefault  bool     // a command that its group runs when none is named
}

// WriteHelp writes the default help page, without colour.
func WriteHelp(w io.Writer, d HelpData) error { return writePage(w, d, unstyled, 0) }

// writePage writes the default help page, wrapped to width columns unless that is 0.
func writePage(w io.Writer, d HelpData, style func(Role, string) string, width int) error {
	p := &helpPage{style: style, width: width}

	p.text(p.paragraphs(cmp.Or(d.Long, d.Short)))

	if d.Deprecated != "" {
		p.text(p.paragraphs("Deprecated: " + d.Deprecated))
	}

	p.section("Usage", strings.Split(d.Usage, "\n"))

	if len(d.Aliases) > 0 {
		name := d.Path[strings.LastIndex(d.Path, " ")+1:]
		p.section("Aliases", []string{strings.Join(append([]string{name}, d.Aliases...), ", ")})
	}

	p.section("Examples", d.Examples)
	commandWidth := 0
	for _, e := range d.Commands {
		commandWidth = max(commandWidth, e.plainName().width())
	}

	for _, s := range d.Sections {
		for _, e := range s.Commands {
			commandWidth = max(commandWidth, e.plainName().width())
		}
	}

	for _, s := range d.Sections {
		p.section(s.Title, p.rows(s.Commands, HelpEntry.plainName, commandWidth))
	}

	p.section("Available Commands", p.rows(d.Commands, HelpEntry.plainName, commandWidth))

	if slices.ContainsFunc(d.Args, func(e HelpEntry) bool { return e.Help != "" }) {
		p.section("Arguments", p.rows(d.Args, HelpEntry.plainName, 0))
	}

	names := 0
	for _, e := range slices.Concat(d.Flags, d.GlobalFlags) {
		names = max(names, e.flagName().width())
	}

	p.section("Flags", p.rows(d.Flags, HelpEntry.flagName, names))
	p.section("Global Flags", p.rows(d.GlobalFlags, HelpEntry.flagName, names))
	p.section("Flag Rules", relationLines(d))

	_, err := w.Write(p.out.Bytes())

	return err
}

// helpPage joins blocks of text with a blank line between them.
type helpPage struct {
	out   bytes.Buffer
	style func(Role, string) string
	width int // columns, or 0 for no limit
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

const (
	sectionIndent = 2
	columnGap     = 3
	narrowest     = 20 // columns that help text needs beside the names
	belowIndent   = 6  // for help text that goes below its name instead
)

// rows lines up names and their help text in two columns. Widths are measured
// before styling, which adds characters that don't show.
func (p *helpPage) rows(entries []HelpEntry, name func(HelpEntry) entryName, width int) []string {
	for _, e := range entries {
		width = max(width, name(e).width())
	}

	column := sectionIndent + width + columnGap
	below := p.width > 0 && p.width-column < narrowest

	if below {
		column = belowIndent
	}

	lines := make([]string, len(entries))

	for i, e := range entries {
		n := name(e)
		gap := strings.Repeat(" ", width-n.width()+columnGap)

		if below {
			gap = "\n" + strings.Repeat(" ", belowIndent)
		}

		help := strings.Join(p.details(e, p.width-column), "\n"+strings.Repeat(" ", column))
		lines[i] = strings.TrimRight(n.indent+p.style(RoleName, n.name)+n.value+gap+help, " \n")
	}

	return lines
}

// names lists the long names of a flag: the name and the aliases.
func (e HelpEntry) names() []string { return slices.Concat([]string{e.Name}, e.Aliases) }

func (e HelpEntry) plainName() entryName { return entryName{name: e.Name} }

func (e HelpEntry) flagName() entryName {
	longs := []string{}
	for _, name := range e.names() {
		if e.Negatable {
			name = "[no-]" + name
		}

		longs = append(longs, "--"+name)
	}

	long := strings.Join(longs, ", ")

	n := entryName{indent: "    ", name: long}
	if e.Short != "" {
		n = entryName{name: "-" + e.Short + ", " + long}
	}

	if e.Type != "" {
		n.value = " " + e.Type
	}

	return n
}

// details returns an entry's help text in lines of up to room columns.
func (p *helpPage) details(e HelpEntry, room int) []string {
	muted := func(text string) string { return p.style(RoleMuted, text) }
	plain := func(text string) string { return text }
	t := &wrapped{room: room, limited: p.width > 0}

	if e.Help != "" {
		t.add(e.Help, plain)
	}

	if len(e.Choices) > 0 {
		t.addWhole("("+strings.Join(e.Choices, ", ")+")", muted)
	}

	if e.Required {
		t.addWhole("(required)", plain)
	}

	if e.IsDefault {
		t.addWhole("(default)", muted)
	}

	if e.Deprecated != "" {
		t.addWhole("(deprecated: "+e.Deprecated+")", plain)
	}

	if e.Default != "" {
		t.addWhole("(default "+e.Default+")", muted)
	}

	if len(e.Env) > 0 {
		t.addWhole("[$"+strings.Join(e.Env, ", $")+"]", muted)
	}

	return t.lines
}

// paragraphs wraps the lines that are too long, and keeps their indentation.
func (p *helpPage) paragraphs(text string) string {
	if p.width == 0 {
		return text
	}

	var lines []string

	for line := range strings.SplitSeq(strings.TrimSpace(text), "\n") {
		words := strings.TrimLeft(line, " ")
		indent := line[:len(line)-len(words)]
		t := &wrapped{room: p.width - len(indent), limited: true}
		t.add(words, func(text string) string { return text })
		lines = append(lines, indent+strings.Join(t.lines, "\n"+indent))
	}

	return strings.Join(lines, "\n")
}

// wrapped is text broken into lines at spaces. It counts a character as one
// column. A word longer than a line stays in one piece.
type wrapped struct {
	room    int
	limited bool
	lines   []string
	used    int // columns of the last line
}

// add appends text after a space. style is applied to the part on each line.
func (t *wrapped) add(text string, style func(string) string) {
	var words []string // of this text, on the last line

	flush := func() {
		if len(words) == 0 {
			return
		}

		last := &t.lines[len(t.lines)-1]
		if *last != "" {
			*last += " "
		}

		*last += style(strings.Join(words, " "))
		words = nil
	}

	for word := range strings.SplitSeq(text, " ") {
		size := utf8.RuneCountInString(word)

		if len(t.lines) == 0 || !t.fits(size) {
			flush()

			t.lines, t.used = append(t.lines, ""), 0
		}

		if t.used > 0 {
			t.used++
		}

		t.used += size
		words = append(words, word)
	}

	flush()
}

// addWhole is add for text that reads best in one piece, if a line can hold it.
func (t *wrapped) addWhole(text string, style func(string) string) {
	size := utf8.RuneCountInString(text)
	if len(t.lines) > 0 && !t.fits(size) && size <= t.room {
		t.lines, t.used = append(t.lines, ""), 0
	}

	t.add(text, style)
}

// fits reports whether a word fits on the last line. An empty line takes any.
func (t *wrapped) fits(size int) bool { return !t.limited || t.used == 0 || t.used+1+size <= t.room }

// wantsHelp reports whether to show help instead of running a command.
func (s *session) wantsHelp() bool {
	clean := len(s.parser.problems)+len(s.globalProblems) == 0

	return s.globals.help || clean && (s.wantHelp || s.call == nil)
}

func (s *session) writeHelp(w io.Writer) error {
	write := s.app.Help
	if write == nil {
		write = func(w io.Writer, d HelpData) error {
			return writePage(w, d, s.styler(s.inv.StdoutTTY), s.width(s.inv.StdoutTTY))
		}
	}

	if err := write(w, s.helpData()); err != nil {
		return fmt.Errorf("writing help: %w", err)
	}

	return nil
}

func (s *session) helpData() HelpData {
	d := HelpData{
		Path: s.path, Short: s.info.short, Long: s.info.long, Usage: s.usage(),
		Deprecated: s.info.deprecated, Aliases: s.info.aliases,
	}
	d.Commands, d.Sections = commandLists(s.info.layout, s.info.defaultName)

	if s.call != nil {
		for _, f := range s.call.binder.forms {
			for _, a := range f {
				d.Args = append(d.Args, HelpEntry{
					Name: strings.Trim(a.usage(), "[]"), Help: a.help, Default: a.def, Choices: a.choices,
				})
			}
		}

		if a := s.call.binder.dashes; a != nil {
			d.Args = append(
				d.Args,
				HelpEntry{Name: strings.Trim(a.usage(), "[]"), Help: "passed on as typed, after --"},
			)
		}

		d.Flags = flagEntries(s.call.binder.flags)
		s.call.binder.showRelations(&d)
	}

	// The root command's page is also the app's page.
	if s.call != nil && s.atTop() {
		d.Short, d.Long = cmp.Or(s.app.Short, d.Short), cmp.Or(s.app.Long, d.Long)
		d.Commands, d.Sections = commandLists(s.app.layout(), "")

		if len(d.Commands)+len(d.Sections) > 0 {
			d.Usage += "\n" + s.path + " <command> [flags]"
		}
	}

	for _, example := range s.info.examples {
		d.Examples = append(d.Examples, s.app.Name+" "+example)
	}

	d.GlobalFlags = flagEntries(s.builtinFlags())
	for i := range d.GlobalFlags {
		d.GlobalFlags[i].Env = nil // listing these on every page would be noise
	}

	return d
}

// builtinFlags returns the built-in flags that apply to the command.
func (s *session) builtinFlags() []*FlagSpec {
	var flags []*FlagSpec

	for _, f := range s.globals.binder.flags {
		if f == s.globals.jsonFlag && s.info.noResult ||
			(f == s.globals.configFlag || f == s.globals.noConfigFlag) && s.info.noConfig {
			continue
		}

		flags = append(flags, f)
	}

	return flags
}

func commandEntries(nodes Commands, defaultName string) []HelpEntry {
	var entries []HelpEntry

	for _, node := range nodes {
		if info := node.describe(); !info.hidden {
			entries = append(
				entries,
				HelpEntry{Name: info.name, Help: info.short, IsDefault: defaultName != "" && info.name == defaultName},
			)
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
			Negatable: f.negatable,
			Aliases:   f.aliases, Deprecated: f.deprecated,
		}
		if !f.count && !f.isBool() {
			e.Type = typeName(f.target.Type())
			if f.placeholder != "" {
				e.Type = f.placeholder
			}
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
	case t == reflect.TypeFor[time.Time]():
		return "date"
	case t == reflect.TypeFor[time.Duration]():
		return "duration"
	case t == reflect.TypeFor[Bytes]():
		return "size"
	case isMap(t):
		return "key=value"
	case t == reflect.TypeFor[Path]():
		return "path"
	case t == reflect.TypeFor[File]():
		return "file"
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

	return append([]HelpData{s.helpData()}, a.pagesUnder(nil, a.nodes(), false)...)
}

// pagesUnder returns the pages of nodes, which are under the groups in trail.
func (a *App) pagesUnder(trail []nodeInfo, nodes Commands, hidden bool) []HelpData {
	var pages []HelpData

	for _, node := range nodes {
		info := node.describe()
		s := a.newSession(Invocation{})

		// Entering each group puts its shared flags in scope.
		below := append(slices.Clip(trail), info)
		for _, group := range below {
			s.enter(s.path+" "+group.name, group)
		}

		page := s.helpData()
		page.Hidden = hidden || info.hidden
		pages = append(append(pages, page), a.pagesUnder(below, info.children, page.Hidden)...)
	}

	return pages
}

// commandLists splits commands as declared into those outside a section and the
// sections that show at least one command.
func commandLists(layout Commands, defaultName string) ([]HelpEntry, []HelpSection) {
	var (
		loose    Commands
		sections []HelpSection
	)

	for _, node := range layout {
		s := node.describe().section
		if s == nil {
			loose = append(loose, node)

			continue
		}

		if entries := commandEntries(s.nodes.flat(), defaultName); len(entries) > 0 {
			sections = append(sections, HelpSection{Title: s.title, Commands: entries})
		}
	}

	return commandEntries(loose, defaultName), sections
}

// showRelations puts the sets of flags of Exclusive, Together and AtLeastOne in d,
// as help shows them: by name, without hidden flags.
func (b *Binder) showRelations(d *HelpData) {
	into := map[relationKind]*[][]string{
		kindExclusive: &d.Exclusive, kindTogether: &d.Together, kindAtLeastOne: &d.AtLeastOne,
	}

	for _, r := range b.relations {
		var shown []string

		for _, name := range r.names {
			if f := b.find(name); f != nil && !f.hidden {
				shown = append(shown, f.name)
			}
		}

		if len(shown) > 1 {
			*into[r.kind] = append(*into[r.kind], shown)
		}
	}
}

// relationLines describes the relationships between flags, one line each.
func relationLines(d HelpData) []string {
	var lines []string

	add := func(sets [][]string, format string) {
		for _, names := range sets {
			labels := make([]string, len(names))
			for i, name := range names {
				labels[i] = "--" + name
			}

			lines = append(lines, fmt.Sprintf(format, strings.Join(labels, ", ")))
		}
	}

	add(d.Exclusive, "at most one of %s")
	add(d.Together, "all or none of %s")
	add(d.AtLeastOne, "at least one of %s")

	return lines
}
