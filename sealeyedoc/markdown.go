package sealeyedoc

import (
	"bytes"
	"cmp"
	"regexp"
	"strings"

	"github.com/asphaltbuffet/sealeye"
)

// Markdown writes one page for each command and group, with links between
// them. The file for "demo add" is demo_add.md.
func Markdown(app *sealeye.App) Files {
	doc := Describe(app)
	files := Files{}

	titles := map[string]string{}
	for _, c := range doc.Commands {
		titles[c.Path] = c.Short
	}

	for _, c := range doc.Commands {
		files[fileBase(c.Path)+".md"] = []byte(markdownPage(c, titles))
	}

	return files
}

func markdownPage(c Command, titles map[string]string) string {
	var p mdPage

	p.add("# " + mdEscape(c.Path))
	p.text(cmp.Or(c.Long, c.Short))

	if c.Deprecated != "" {
		p.add("**Deprecated:** " + mdEscape(c.Deprecated))
	}

	p.section("Usage", func() { p.fence("text", c.Usage) })

	if len(c.Aliases) > 0 {
		p.section("Aliases", func() { p.list(mdCodes(c.Aliases)) })
	}

	p.section("Examples", func() { p.fence("sh", c.Examples) })

	for _, s := range c.Sections {
		p.section(s.Title, func() { p.commands(s.Commands, c.Path) })
	}

	p.section("Available Commands", func() { p.commands(c.Commands, c.Path) })
	p.section("Arguments", func() {
		for _, e := range c.Arguments {
			p.item(mdCode(e.Name), e)
		}
	})
	p.section("Flags", func() { p.flags(c.Flags) })
	p.section("Global Flags", func() { p.flags(c.GlobalFlags) })
	p.section("Flag Rules", func() {
		var items []string
		for _, line := range c.relations() {
			items = append(items, mdRule(line))
		}

		p.list(items)
	})

	if parent := parentOf(c.Path); parent != "" {
		p.section("See Also", func() {
			item := "[" + mdEscape(parent) + "](" + fileBase(parent) + ".md)"
			if short := titles[parent]; short != "" {
				item += ": " + mdEscape(short)
			}

			p.list([]string{item})
		})
	}

	return p.out.String()
}

// mdPage joins blocks with a blank line between them. A section whose body
// writes nothing leaves no heading.
type mdPage struct{ out bytes.Buffer }

func (p *mdPage) add(block string) {
	if p.out.Len() > 0 {
		p.out.WriteString("\n")
	}

	p.out.WriteString(block + "\n")
}

func (p *mdPage) section(title string, body func()) {
	start := p.out.Len()
	p.add("## " + mdEscape(title))

	filled := p.out.Len()

	body()

	if p.out.Len() == filled {
		p.out.Truncate(start)
	}
}

// text writes paragraphs and the indented lines between them, as code.
func (p *mdPage) text(text string) {
	for _, b := range blocks(text) {
		if b.literal {
			p.fence("text", b.lines)

			continue
		}

		lines := make([]string, len(b.lines))
		for i, l := range b.lines {
			lines[i] = mdLine(l)
		}

		p.add(strings.Join(lines, "\n"))
	}
}

// minFence is the shortest fence of a code block.
const minFence = 3

func (p *mdPage) fence(lang string, lines []string) {
	if len(lines) == 0 {
		return
	}

	body := strings.Join(lines, "\n")
	fence := strings.Repeat("`", max(minFence, longestRun(body, '`')+1))
	p.add(fence + lang + "\n" + body + "\n" + fence)
}

func (p *mdPage) list(items []string, marker ...string) {
	m := "- "
	if len(marker) > 0 {
		m = marker[0]
	}

	if len(items) > 0 {
		p.add(m + strings.Join(items, "\n"+m))
	}
}

func (p *mdPage) commands(entries []Entry, parent string) {
	var items []string

	for _, e := range entries {
		item := "[" + mdCode(e.Name) + "](" + fileBase(parent+" "+e.Name) + ".md)"
		if e.Help != "" {
			item += ": " + mdEscape(e.Help)
		}

		if e.IsDefault {
			item += " (default)"
		}

		items = append(items, item)
	}

	p.list(items)
}

func (p *mdPage) flags(entries []Entry) {
	var items []string

	for _, e := range entries {
		names, value := e.flagNames()
		label := mdCode(strings.Join(names, ", "))

		if value != "" {
			label += " *" + mdEscape(value) + "*"
		}

		items = append(items, entryItem(label, e))
	}

	p.list(items)
}

func (p *mdPage) item(label string, e Entry) { p.list([]string{entryItem(label, e)}) }

// entryItem writes the label, the help, and what else is known.
func entryItem(label string, e Entry) string {
	item := label

	if e.Help != "" {
		item += ": " + mdEscape(e.Help)
	}

	var parts []string

	for _, d := range e.details() {
		if len(d.values) == 0 {
			parts = append(parts, d.label)

			continue
		}

		values := make([]string, len(d.values))
		for i, v := range d.values {
			values[i] = mdCode(v)
			if d.text {
				values[i] = mdEscape(v)
			}
		}

		parts = append(parts, d.label+": "+strings.Join(values, ", "))
	}

	if len(parts) > 0 {
		item += " (" + strings.Join(parts, "; ") + ")"
	}

	return item
}

func mdCodes(values []string) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = mdCode(v)
	}

	return out
}

// mdRule writes a flag rule such as "at most one of --a, --b" with the flags as code.
func mdRule(line string) string {
	head, flags, _ := strings.Cut(line, " of ")

	return head + " of " + strings.Join(mdCodes(strings.Split(flags, ", ")), ", ")
}

// mdCode writes text as a code span.
func mdCode(text string) string {
	text = oneLine(text)
	fence := strings.Repeat("`", longestRun(text, '`')+1)

	padded := strings.HasPrefix(text, " ") && strings.HasSuffix(text, " ") && strings.TrimSpace(text) != ""
	if padded || strings.HasPrefix(text, "`") || strings.HasSuffix(text, "`") {
		text = " " + text + " "
	}

	return fence + text + fence
}

func longestRun(text string, r rune) int {
	longest, run := 0, 0

	for _, c := range text {
		if c == r {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}

	return longest
}

// mdEscape writes text so that Markdown shows it as it is, on one line.
func mdEscape(text string) string {
	return mdLine(strings.Join(strings.Fields(text), " "))
}

var numbered = regexp.MustCompile(`^(\d+)([.)])`)

// mdLine escapes the characters that mean something in Markdown, and those at
// the start of a line that start a heading, list or rule.
func mdLine(line string) string {
	line = strings.NewReplacer(
		`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`,
		"<", `\<`, ">", `\>`, "|", `\|`, "~", `\~`, "&", `\&`,
	).Replace(line)

	switch {
	case line == "":
	case strings.ContainsRune("#+-=", rune(line[0])):
		line = `\` + line
	default:
		line = numbered.ReplaceAllString(line, `$1\$2`)
	}

	return line
}
