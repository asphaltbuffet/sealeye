// Package sealeyedoc writes reference documentation for a Sealeye app: Markdown
// and ReST, one page for each command and group, and YAML or JSON, one file
// for the whole app.
//
// Call it from a program that [go generate] runs in the app's repository. The
// app itself gets no command for it, and an app that doesn't import this
// package doesn't link it.
//
// All formats use the data that help uses, see [sealeye.HelpData]. Hidden
// commands and flags are left out. The output holds no dates or version
// numbers, so the same app always gives the same files.
//
// [go generate]: https://go.dev/blog/generate
package sealeyedoc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/asphaltbuffet/sealeye"
)

// Document describes a whole app. JSON and YAML hold it, with the field names
// in the tags. Fields that are empty are left out.
type Document struct {
	Name     string    `json:"name"`     // the app's name
	Commands []Command `json:"commands"` // the app's own page first, then every command and group in the order of the help pages
}

// Command is one page: the app's own, a group or a command.
type Command struct {
	Path        string     `json:"path"` // such as "demo add aoc"
	Short       string     `json:"short,omitempty"`
	Long        string     `json:"long,omitempty"`
	Usage       []string   `json:"usage"` // one line, or two if the app has both a root command and subcommands
	Deprecated  string     `json:"deprecated,omitempty"`
	Aliases     []string   `json:"aliases,omitempty"`
	Examples    []string   `json:"examples,omitempty"` // complete command lines, including the app's name
	Commands    []Entry    `json:"commands,omitempty"` // those outside a section
	Sections    []Section  `json:"sections,omitempty"`
	Arguments   []Entry    `json:"arguments,omitempty"`
	Flags       []Entry    `json:"flags,omitempty"`        // including those inherited from the app and groups above
	GlobalFlags []Entry    `json:"global_flags,omitempty"` // the built-in ones
	Exclusive   [][]string `json:"exclusive,omitempty"`    // sets of flag names, without dashes, of which at most one may be used
	Together    [][]string `json:"together,omitempty"`     // sets of flag names that are all used or none is
	AtLeastOne  [][]string `json:"at_least_one,omitempty"` // sets of flag names of which one or more is needed
}

// Section is a titled list of commands.
type Section struct {
	Title    string  `json:"title"`
	Commands []Entry `json:"commands"`
}

// Entry describes a command, argument or flag.
type Entry struct {
	Name       string   `json:"name"`                 // without dashes
	ShortName  string   `json:"short_name,omitempty"` // a flag's one-character name
	Type       string   `json:"type,omitempty"`       // a flag's value, such as "string"; empty if it takes none
	Help       string   `json:"help,omitempty"`
	Default    string   `json:"default,omitempty"`
	Required   bool     `json:"required,omitempty"`
	Choices    []string `json:"choices,omitempty"`
	Env        []string `json:"env,omitempty"`
	Negatable  bool     `json:"negatable,omitempty"` // a flag that --no-name turns off
	Aliases    []string `json:"aliases,omitempty"`   // other long names of a flag
	Deprecated string   `json:"deprecated,omitempty"`
	IsDefault  bool     `json:"default_command,omitempty"` // a command that its group runs when none is named
}

// Describe returns what the documentation says about app. It is a pure
// function of the definition.
func Describe(app *sealeye.App) Document {
	doc := Document{Name: app.Name}

	for _, d := range app.Pages() {
		if d.Hidden {
			continue
		}

		c := Command{
			Path: d.Path, Short: d.Short, Long: d.Long, Usage: strings.Split(d.Usage, "\n"),
			Deprecated: d.Deprecated, Aliases: d.Aliases, Examples: d.Examples,
			Commands: entries(d.Commands), Arguments: entries(d.Args), Flags: entries(d.Flags),
			GlobalFlags: entries(d.GlobalFlags),
			Exclusive:   d.Exclusive, Together: d.Together, AtLeastOne: d.AtLeastOne,
		}

		for _, s := range d.Sections {
			c.Sections = append(c.Sections, Section{Title: s.Title, Commands: entries(s.Commands)})
		}

		doc.Commands = append(doc.Commands, c)
	}

	return doc
}

func entries(in []sealeye.HelpEntry) []Entry {
	var out []Entry

	for _, e := range in {
		out = append(out, Entry{
			Name: e.Name, ShortName: e.Short, Type: e.Type, Help: e.Help, Default: e.Default,
			Required: e.Required, Choices: e.Choices, Env: e.Env, Negatable: e.Negatable,
			Aliases: e.Aliases, Deprecated: e.Deprecated, IsDefault: e.IsDefault,
		})
	}

	return out
}

// JSON describes the whole app as one JSON document, see [Document].
func JSON(app *sealeye.App) ([]byte, error) {
	var out bytes.Buffer

	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")

	if err := enc.Encode(Describe(app)); err != nil {
		return nil, fmt.Errorf("encoding the documentation as JSON: %w", err)
	}

	return out.Bytes(), nil
}

// YAML describes the whole app as one YAML document. It has the same fields as
// [JSON], see [Document].
func YAML(app *sealeye.App) ([]byte, error) {
	return marshalYAML(Describe(app)), nil
}

// Files are the pages of a format, by file name.
type Files map[string][]byte

// Write puts the files in dir, which is made if it doesn't exist. Files that
// are there stay, and those with the same names are replaced.
func (f Files) Write(dir string) error {
	names := make([]string, 0, len(f))

	for name := range f {
		if !filepath.IsLocal(name) {
			return fmt.Errorf("writing documentation: %q is not inside the directory", name)
		}

		names = append(names, name)
	}

	slices.Sort(names)

	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("writing documentation: %w", err)
	}

	for _, name := range names {
		if err := os.WriteFile(
			filepath.Join(dir, name),
			f[name],
			0o600,
		); err != nil {
			return fmt.Errorf("writing documentation: %w", err)
		}
	}

	return nil
}

// fileBase names the page of a command: "demo add" is "demo_add".
func fileBase(path string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '.':
			return r
		default:
			return '_'
		}
	}, path)
}

// parentOf returns the path of the page above path, or "" at the top.
func parentOf(path string) string {
	if parent, _, ok := strings.CutLast(path, " "); ok {
		return parent
	}

	return ""
}

// detail is one fact about a flag or argument, such as its default.
type detail struct {
	label  string
	values []string
	text   bool // the values are prose, not things to type
}

func (e Entry) details() []detail {
	var out []detail

	if e.Required {
		out = append(out, detail{label: "Required"})
	}

	if e.Default != "" {
		out = append(out, detail{label: "Default", values: []string{e.Default}})
	}

	if len(e.Choices) > 0 {
		out = append(out, detail{label: "One of", values: e.Choices})
	}

	if len(e.Env) > 0 {
		out = append(out, detail{label: "Environment", values: e.Env})
	}

	if e.Deprecated != "" {
		out = append(out, detail{label: "Deprecated", values: []string{e.Deprecated}, text: true})
	}

	return out
}

// flagNames returns the flag as help writes it: "-t, --tag, --label", and the
// type of its value.
func (e Entry) flagNames() ([]string, string) {
	var names []string

	for _, n := range slices.Concat([]string{e.Name}, e.Aliases) {
		if e.Negatable {
			n = "[no-]" + n
		}

		names = append(names, "--"+n)
	}

	if e.ShortName != "" {
		names = append([]string{"-" + e.ShortName}, names...)
	}

	return names, e.Type
}

// relations returns the flag rules as help writes them.
func (c Command) relations() []string {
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

	add(c.Exclusive, "at most one of %s")
	add(c.Together, "all or none of %s")
	add(c.AtLeastOne, "at least one of %s")

	return lines
}

// block is a paragraph, or lines to show as they are.
type block struct {
	lines   []string
	literal bool
}

// blocks splits text into paragraphs, with indented lines kept apart as they
// are, as the manual page does.
func blocks(text string) []block {
	var (
		out []block
		gap bool
	)

	for line := range strings.SplitSeq(strings.Trim(text, "\n"), "\n") {
		line = strings.TrimRight(line, " \t")
		if line == "" {
			gap = true

			continue
		}

		indented := line[0] == ' ' || line[0] == '\t'
		last := len(out) - 1

		switch {
		case last >= 0 && out[last].literal && indented:
			if gap {
				out[last].lines = append(out[last].lines, "")
			}

			out[last].lines = append(out[last].lines, line)
		case last >= 0 && !out[last].literal && !indented && !gap:
			out[last].lines = append(out[last].lines, line)
		default:
			out = append(out, block{lines: []string{line}, literal: indented})
		}

		gap = false
	}

	for i := range out {
		if out[i].literal {
			out[i].lines = dedent(out[i].lines)
		}
	}

	return out
}

func dedent(lines []string) []string {
	common := -1

	for _, l := range lines {
		if l == "" {
			continue
		}

		n := len(l) - len(strings.TrimLeft(l, " \t"))
		if common < 0 || n < common {
			common = n
		}
	}

	out := make([]string, len(lines))
	for i, l := range lines {
		if l != "" {
			out[i] = l[common:]
		}
	}

	return out
}

// oneLine returns text for a code span or inline literal, which can't hold a
// line break. Text with a control character is quoted, so that the newline
// shows as \n instead of turning into a space.
func oneLine(text string) string {
	if strings.ContainsFunc(text, unicode.IsControl) {
		return strconv.Quote(text)
	}

	return text
}
