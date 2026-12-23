package sealeye

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Suggestion is a value that a shell may offer. Zsh and fish show Help beside it;
// bash offers the value alone. An empty Help shows nothing.
type Suggestion struct{ Value, Help string }

// SuggestFunc returns values that a shell may offer for a flag or argument. See
// [FlagSpec.Suggest].
type SuggestFunc func(ctx context.Context, io *IO) ([]Suggestion, error)

// completion is what a shell may offer for an unfinished word.
type completion struct {
	files      bool   // offer file names instead of the candidates
	prefix     string // "--site=" if the word also names the flag, which every value then repeats
	candidates []candidate
}

type candidate struct{ value, help string }

// preferFitting settles whether to offer the candidates or file names, if both are
// possible: file names, unless a candidate starts with the word.
func (c *completion) preferFitting(word string) {
	if !c.files {
		return
	}

	if slices.ContainsFunc(c.candidates, func(c candidate) bool { return strings.HasPrefix(c.value, word) }) {
		c.files = false
	} else {
		c.candidates = nil
	}
}

// complete works out what could take the place of the last word, which is
// unfinished and may be empty. The words replace the run's arguments.
func (s *session) complete(ctx context.Context, streams *IO, words []string) (completion, error) {
	last := len(words) - 1
	word := words[last]

	s.inv.Args = words[:last]
	s.parse()

	p := s.parser

	switch {
	case p.pending != nil:
		return s.flagValues(ctx, streams, p.pending, "")
	case s.call == nil && len(p.problems) > 0, s.call != nil && s.wantHelp:
		return completion{}, nil
	case p.ended && p.keepsAfter():
		return completion{}, nil
	case p.ended:
		found, err := s.argValues(ctx, streams)
		found.preferFitting(word)

		return found, err
	case strings.HasPrefix(word, "--") && strings.Contains(word, "="):
		name, _, _ := strings.Cut(word[2:], "=")

		f := p.lookup(word)
		if f == nil || !f.hasName(name) { // the negative form takes no value
			return completion{}, nil
		}

		return s.flagValues(ctx, streams, f, f.label()+"=")
	case word == "-" || p.isFlag(word):
		return completion{candidates: s.flagNames()}, nil
	case s.defaulted != nil:
		return completion{candidates: s.commandNames(s.defaulted.children)}, nil
	case s.call == nil:
		return completion{candidates: s.commandNames(s.info.children)}, nil
	}

	found, err := s.argValues(ctx, streams)

	// A command can stand here too. An app that has none keeps the place for its
	// argument.
	if s.canNameCommand() && len(s.app.Commands.flat()) > 0 {
		found.candidates = append(s.commandNames(s.app.nodes()), found.candidates...)
	}

	found.preferFitting(word)

	if word == "" && !s.takesMore() {
		found.candidates = append(found.candidates, s.flagNames()...)
	}

	return found, err
}

// canNameCommand reports whether the line has led to the root command only
// because it names no other one yet. Shared flags may come before a command's name.
func (s *session) canNameCommand() bool {
	return s.atTop() && len(s.parser.args) == 0 &&
		!slices.ContainsFunc(s.call.binder.flags, func(f *FlagSpec) bool { return f.given && f.share == nil })
}

func (s *session) commandNames(nodes Commands) []candidate {
	var current Commands

	for _, node := range nodes {
		if node.describe().deprecated == "" {
			current = append(current, node)
		}
	}

	names := candidates("", commandEntries(current, ""))

	if s.atTop() && !s.wantHelp && s.app.builtins().Help.Long != "" {
		names = append(names, candidate{value: helpCommand, help: "show help for a command"})
	}

	return names
}

// flagNames lists the flags that can still be used.
func (s *session) flagNames() []candidate {
	unused := func(flags []*FlagSpec) []*FlagSpec {
		return slices.DeleteFunc(slices.Clone(flags), func(f *FlagSpec) bool {
			return f.given && !f.count && !repeats(f.target.Type())
		})
	}

	var own []*FlagSpec
	if s.call != nil {
		own = s.call.binder.flags
	}

	return slices.Concat(
		candidates("--", flagEntries(unused(own))),
		candidates("--", flagEntries(unused(s.builtinFlags()))),
	)
}

func candidates(prefix string, entries []HelpEntry) []candidate {
	found := make([]candidate, 0, len(entries))

	for _, e := range entries {
		if e.Deprecated != "" {
			continue
		}

		help, _, _ := strings.Cut(e.Help, "\n")
		help = strings.ReplaceAll(help, "\t", " ")

		for _, name := range e.names() {
			found = append(found, candidate{value: prefix + name, help: help})

			if e.Negatable {
				found = append(found, candidate{value: prefix + "no-" + name, help: "turn off " + prefix + name})
			}
		}
	}

	return found
}

func (s *session) flagValues(ctx context.Context, streams *IO, f *FlagSpec, prefix string) (completion, error) {
	s.fillSoFar()

	return f.completion(ctx, streams, f.label(), prefix)
}

// takesMore reports whether some shape has an argument after the ones given.
func (s *session) takesMore() bool {
	return slices.ContainsFunc(s.call.binder.forms, func(f form) bool { return f.next(len(s.parser.args)) != nil })
}

// next returns the argument that follows n others, or nil.
func (f form) next(n int) *ArgSpec {
	if last := len(f) - 1; last >= 0 && f[last].list {
		n = min(n, last)
	}

	if n >= len(f) {
		return nil
	}

	return &f[n]
}

// argValues combines what each shape accepts as the next argument.
func (s *session) argValues(ctx context.Context, streams *IO) (completion, error) {
	s.fillSoFar()

	var all completion

	for _, f := range s.call.binder.forms {
		arg := f.next(len(s.parser.args))
		if arg == nil {
			continue
		}

		found, err := arg.completion(ctx, streams, arg.label(), "")
		if err != nil {
			return completion{}, err
		}

		all.files = all.files || found.files
		all.candidates = append(all.candidates, found.candidates...)
	}

	return all, nil
}

// fillSoFar fills the input from the finished words, for functions that suggest
// values. Mistakes don't matter yet.
func (s *session) fillSoFar() {
	if s.call == nil {
		return
	}

	// A Tab must not wait on the disk to check a value that is already there.
	s.completing = true

	s.fillFlags(s.call.binder)

	for _, f := range s.call.binder.forms {
		if _, most := f.limits(); most < 0 || len(s.parser.args) <= most {
			fillForm(f, s.parser.args, s.conv())
		}
	}
}

func (f field) completion(ctx context.Context, streams *IO, label, prefix string) (completion, error) {
	var values []Suggestion

	for _, choice := range f.choices {
		values = append(values, Suggestion{Value: choice})
	}

	switch {
	case f.files || (f.suggest == nil && len(f.choices) == 0 && namesFile(f.target.Type())):
		return completion{files: true, prefix: prefix}, nil
	case f.suggest != nil:
		// Only the shell's answer may reach stdout.
		quiet := *streams
		quiet.Out = io.Discard

		var err error
		if values, err = f.suggest(ctx, &quiet); err != nil {
			return completion{}, fmt.Errorf("suggesting values for %s: %w", label, err)
		}
	case len(values) == 0 && f.isBool():
		values = []Suggestion{{Value: "true"}, {Value: "false"}}
	}

	found := completion{prefix: prefix}

	for _, s := range values {
		if !strings.ContainsAny(s.Value, "\n\r\t") { // the shells' answers are lines with tabs
			found.candidates = append(found.candidates, candidate{value: prefix + s.Value, help: shellHelp(s.Help)})
		}
	}

	return found, nil
}

// shellHelp puts a description on one line, with single spaces: the shells' answers are
// lines, and zsh and fish split them at tabs.
func shellHelp(text string) string { return strings.Join(strings.Fields(text), " ") }
