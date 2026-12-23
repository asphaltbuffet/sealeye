package sealeyedoc

import (
	"cmp"
	"strings"
	"unicode/utf8"

	"github.com/asphaltbuffet/sealeye"
)

// ReST writes one page for each command and group, with links between them.
// The links are the :doc: role of Sphinx. The file for "demo add" is demo_add.rst.
func ReST(app *sealeye.App) Files {
	doc := Describe(app)
	files := Files{}

	titles := map[string]string{}
	for _, c := range doc.Commands {
		titles[c.Path] = c.Short
	}

	for _, c := range doc.Commands {
		files[fileBase(c.Path)+".rst"] = []byte(restPage(c, titles))
	}

	return files
}

func restPage(c Command, titles map[string]string) string {
	var p mdPage // pages are built the same way: blocks with a blank line between

	p.add(restTitle(c.Path, '='))
	p.restText(cmp.Or(c.Long, c.Short))

	if c.Deprecated != "" {
		p.add("**Deprecated:** " + restEscape(c.Deprecated))
	}

	rest := restSections{&p}

	rest.section("Usage", func() { p.literalBlock(c.Usage) })

	if len(c.Aliases) > 0 {
		rest.section("Aliases", func() { p.list(restCodes(c.Aliases), "* ") })
	}

	rest.section("Examples", func() { p.literalBlock(c.Examples) })

	for _, s := range c.Sections {
		rest.section(s.Title, func() { rest.commands(s.Commands, c.Path) })
	}

	rest.section("Available Commands", func() { rest.commands(c.Commands, c.Path) })
	rest.section("Arguments", func() {
		for _, e := range c.Arguments {
			p.list([]string{restEntry(restCode(e.Name), e)}, "* ")
		}
	})
	rest.section("Flags", func() { rest.flags(c.Flags) })
	rest.section("Global Flags", func() { rest.flags(c.GlobalFlags) })
	rest.section("Flag Rules", func() {
		var items []string
		for _, line := range c.relations() {
			head, flags, _ := strings.Cut(line, " of ")
			items = append(items, head+" of "+strings.Join(restCodes(strings.Split(flags, ", ")), ", "))
		}

		p.list(items, "* ")
	})

	if parent := parentOf(c.Path); parent != "" {
		rest.section("See Also", func() {
			item := restLink(parent)
			if short := titles[parent]; short != "" {
				item += ": " + restEscape(short)
			}

			p.list([]string{item}, "* ")
		})
	}

	return p.out.String()
}

type restSections struct{ p *mdPage }

// section writes a heading, unless body writes nothing.
func (r restSections) section(title string, body func()) {
	start := r.p.out.Len()
	r.p.add(restTitle(title, '-'))

	filled := r.p.out.Len()

	body()

	if r.p.out.Len() == filled {
		r.p.out.Truncate(start)
	}
}

func (r restSections) commands(entries []Entry, parent string) {
	var items []string

	for _, e := range entries {
		item := restLink(parent + " " + e.Name)
		if e.Help != "" {
			item += ": " + restEscape(e.Help)
		}

		if e.IsDefault {
			item += " (default)"
		}

		items = append(items, item)
	}

	r.p.list(items, "* ")
}

func (r restSections) flags(entries []Entry) {
	var items []string

	for _, e := range entries {
		names, value := e.flagNames()
		label := restCode(strings.Join(names, ", "))

		if value != "" {
			label += " *" + restEscape(value) + "*"
		}

		items = append(items, restEntry(label, e))
	}

	r.p.list(items, "* ")
}

func restEntry(label string, e Entry) string {
	item := label

	if e.Help != "" {
		item += ": " + restEscape(e.Help)
	}

	var parts []string

	for _, d := range e.details() {
		if len(d.values) == 0 {
			parts = append(parts, d.label)

			continue
		}

		values := make([]string, len(d.values))
		for i, v := range d.values {
			values[i] = restCode(v)
			if d.text {
				values[i] = restEscape(v)
			}
		}

		parts = append(parts, d.label+": "+strings.Join(values, ", "))
	}

	if len(parts) > 0 {
		item += " (" + strings.Join(parts, "; ") + ")"
	}

	return item
}

// restText writes paragraphs, and the indented lines between them as literal blocks.
func (p *mdPage) restText(text string) {
	for _, b := range blocks(text) {
		if b.literal {
			p.literalBlock(b.lines)

			continue
		}

		lines := make([]string, len(b.lines))
		for i, l := range b.lines {
			lines[i] = restLine(l)
		}

		p.add(strings.Join(lines, "\n"))
	}
}

func (p *mdPage) literalBlock(lines []string) {
	if len(lines) == 0 {
		return
	}

	var indented []string

	for l := range strings.SplitSeq(strings.Join(lines, "\n"), "\n") {
		if l != "" {
			l = "    " + l
		}

		indented = append(indented, l)
	}

	p.add("::\n\n" + strings.Join(indented, "\n"))
}

// restTitle underlines text. The underline has to be as long as the text is wide.
func restTitle(text string, under rune) string {
	text = strings.Join(strings.Fields(text), " ")
	escaped := restLine(text)

	return escaped + "\n" + strings.Repeat(string(under), utf8.RuneCountInString(escaped))
}

func restLink(path string) string {
	label := strings.NewReplacer(`\`, `\\`, "`", "\\`", "<", `\<`, ">", `\>`).Replace(path)

	return ":doc:`" + label + " <" + fileBase(path) + ">`"
}

func restCodes(values []string) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = restCode(v)
	}

	return out
}

// restCode writes text as an inline literal. If that can't hold it, the text is
// written plain.
func restCode(text string) string {
	text = oneLine(text)
	if text == "" || strings.Contains(text, "`") || strings.HasSuffix(text, `\`) {
		return restLine(text)
	}

	if text != strings.TrimSpace(text) {
		text = `"` + text + `"` // a literal can't start or end with space
	}

	return "``" + text + "``"
}

func restEscape(text string) string { return restLine(strings.Join(strings.Fields(text), " ")) }

// restLine escapes the characters that mean something in ReST, those at the
// start of a line that start a list, comment or table, and a trailing "::".
func restLine(line string) string {
	line = strings.NewReplacer(`\`, `\\`, "`", "\\`", "*", `\*`, "|", `\|`, "_", `\_`).Replace(line)

	if line != "" && strings.ContainsRune(".-+:>=~^\"'#()0123456789", rune(line[0])) {
		line = `\` + line
	}

	if before, ok := strings.CutSuffix(line, "::"); ok {
		line = before + `:\:`
	}

	return line
}
