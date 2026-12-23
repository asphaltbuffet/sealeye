package sealeye

import (
	"bytes"
	"cmp"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/asphaltbuffet/sealeye/version"
)

// writeMan writes one manual page for the app and all its commands, in the man
// macros of roff.
func (a *App) writeMan(w io.Writer, build version.Info) error {
	pages := slices.DeleteFunc(a.Pages(), func(d HelpData) bool { return d.Hidden })
	top, commands := pages[0], pages[1:]
	builtin := flagEntries(a.newGlobals().binder.flags)

	p := new(manPage)
	p.title(a.Name, build)

	p.line(".SH NAME")
	p.line(roff(a.Name) + summary(top.Short))
	p.line(".SH SYNOPSIS")
	p.usage(top)
	p.section("DESCRIPTION", func() { p.text(cmp.Or(top.Long, top.Short)) })
	p.section("ARGUMENTS", func() { p.entries(top.Args, HelpEntry.plainName) })
	p.section("OPTIONS", func() { p.entries(top.Flags, HelpEntry.flagName) })
	p.section("EXAMPLES", func() { p.literal(top.Examples) })
	defaults := map[string]string{} // path of a default command to the path of its group
	under := map[string]string{}    // command path to the title of its section
	for _, d := range pages {
		for _, e := range d.Commands {
			if e.IsDefault {
				defaults[d.Path+" "+e.Name] = d.Path
			}
		}

		for _, s := range d.Sections {
			for _, e := range s.Commands {
				under[d.Path+" "+e.Name] = s.Title
				if e.IsDefault {
					defaults[d.Path+" "+e.Name] = d.Path
				}
			}
		}
	}

	p.section("COMMANDS", func() {
		for _, d := range commands {
			p.command(d, under[d.Path], defaults[d.Path])
		}
	})
	p.section("GLOBAL OPTIONS", func() { p.entries(builtin, HelpEntry.flagName) })
	p.section("ENVIRONMENT", func() { p.environment(builtin, pages) })

	if _, err := w.Write(p.out.Bytes()); err != nil {
		return fmt.Errorf("writing the manual page: %w", err)
	}

	return nil
}

type manPage struct{ out bytes.Buffer }

func (p *manPage) line(text string) { p.out.WriteString(text + "\n") }

func (p *manPage) title(name string, build version.Info) {
	date, _, _ := strings.Cut(build.Date, "T")
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		date = "" // unknown, or not a date
	}

	release := strings.ReplaceAll(roff(name+" "+build.Version), `"`, `\(dq`)
	p.line(fmt.Sprintf(`.TH %s 1 "%s" "%s"`, roff(strings.ToUpper(name)), date, release))
}

func summary(short string) string {
	if short == "" {
		return ""
	}

	// The name comes first, so a dot here doesn't start the line.
	return ` \- ` + strings.TrimPrefix(roff(short), `\&`)
}

// section writes a heading, unless body writes nothing.
func (p *manPage) section(title string, body func()) {
	start := p.out.Len()
	p.line(".SH " + title)

	filled := p.out.Len()
	body()

	if p.out.Len() == filled {
		p.out.Truncate(start)
	}
}

func (p *manPage) usage(d HelpData) {
	for i, usage := range strings.Split(d.Usage, "\n") {
		if i > 0 {
			p.line(".br")
		}

		p.line(`\fB` + roff(d.Path) + `\fR` + roff(strings.TrimPrefix(usage, d.Path)))
	}
}

// text writes paragraphs. Lines are filled, except that indented ones stay as
// they are.
func (p *manPage) text(text string) {
	literal, gap := false, false

	for line := range strings.SplitSeq(strings.Trim(text, "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			gap = true

			continue
		}

		indented := line[0] == ' ' || line[0] == '\t'

		if literal && !indented {
			p.line(".fi")
		}

		switch {
		case gap && literal && indented:
			p.line("")
		case gap:
			p.line(".PP")
		}

		if indented && !literal {
			p.line(".nf")
		}

		p.line(roff(line))

		literal, gap = indented, false
	}

	if literal {
		p.line(".fi")
	}
}

func (p *manPage) literal(lines []string) {
	if len(lines) == 0 {
		return
	}

	p.line(".nf")

	for _, line := range lines {
		p.line("  " + roff(line))
	}

	p.line(".fi")
}

func (p *manPage) entries(entries []HelpEntry, name func(HelpEntry) entryName) {
	plain := &helpPage{style: unstyled}

	for _, e := range entries {
		n := name(e)

		p.line(".TP")
		p.line(`\fB` + roff(n.name) + `\fR` + roff(n.value))

		if details := strings.Join(plain.details(e, 0), "\n"); details != "" {
			p.line(roff(details))
		}
	}
}

func (p *manPage) command(d HelpData, section, defaultOf string) {
	p.line(".SS " + roff(d.Path))
	p.usage(d)

	paragraph := func(text string) {
		if text != "" {
			p.line(".PP")
			p.text(text)
		}
	}

	if section != "" {
		paragraph("Section: " + section)
	}

	paragraph(cmp.Or(d.Long, d.Short))

	if defaultOf != "" {
		paragraph("Default command of " + defaultOf + ".")
	}

	if d.Deprecated != "" {
		paragraph("Deprecated: " + d.Deprecated)
	}

	if len(d.Aliases) > 0 {
		paragraph("Aliases: " + strings.Join(d.Aliases, ", "))
	}

	p.entries(d.Args, HelpEntry.plainName)
	p.entries(d.Flags, HelpEntry.flagName)

	if lines := relationLines(d); len(lines) > 0 {
		paragraph("Flag rules:")
		p.literal(lines)
	}

	if len(d.Examples) > 0 {
		paragraph("Examples:")
		p.literal(d.Examples)
	}
}

// environment lists every variable with the flags that it fills.
func (p *manPage) environment(builtin []HelpEntry, pages []HelpData) {
	uses := map[string][]string{}

	add := func(flags []HelpEntry, where string) {
		for _, e := range flags {
			for _, name := range e.Env {
				uses[name] = append(uses[name], "--"+e.Name+where)
			}
		}
	}

	add(builtin, "")
	add(pages[0].Flags, "")

	for _, d := range pages[1:] {
		add(d.Flags, " of "+d.Path)
	}

	for _, name := range slices.Sorted(maps.Keys(uses)) {
		p.line(".TP")
		p.line(`\fB` + roff(name) + `\fR`)
		p.line("Sets " + roff(strings.Join(uses[name], ", ")) + ".")
	}
}

// roff escapes text so that it is shown as it is written.
func roff(text string) string {
	text = strings.NewReplacer(
		`\`, `\e`, "-", `\-`, "'", `\(aq`, "`", `\(ga`, "^", `\(ha`, "~", `\(ti`, "\n.", "\n\\&.",
	).Replace(text)

	if strings.HasPrefix(text, ".") {
		text = `\&` + text
	}

	return text
}
