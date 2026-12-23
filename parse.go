package sealeye

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// parser splits a command line into flags and arguments. It records what was
// typed; converting and checking values happens later.
type parser struct {
	builtin   *Binder   // the built-in flags; nil when only a command's are wanted
	shared    []*Binder // the shared flags in scope, until a command is entered
	own       *Binder   // the command's flags, once it is entered
	args      []string
	problems  []string
	pending   *FlagSpec               // the last flag, if the line ends before its value
	ended     bool                    // "--" was seen
	after     []string                // what follows "--", for a command that keeps it
	unknown   bool                    // an unknown flag was seen, so args may be wrong
	misplaced func(label string) bool // reports whether a later command accepts the flag
}

// binders lists where flags are looked up: the built-in flags, then the
// command's, or the shared flags in scope while no command is entered.
func (p *parser) binders() []*Binder {
	var all []*Binder

	if p.builtin != nil {
		all = append(all, p.builtin)
	}

	if p.own != nil {
		return append(all, p.own)
	}

	return append(all, p.shared...)
}

// isFlag reports whether a token is a flag rather than an argument.
func (p *parser) isFlag(token string) bool {
	if len(token) < 2 || token[0] != '-' {
		return false
	}

	// A negative number is an argument unless that digit is a flag.
	if c := token[1]; c == '.' || c >= '0' && c <= '9' {
		return p.short(token[1:2]) != nil
	}

	return true
}

// long finds the flag with a long name, or the negatable flag whose negative
// form it is.
func (p *parser) long(name string) *FlagSpec {
	if name == "" {
		return nil
	}

	for _, b := range p.binders() {
		if f := b.find(name); f != nil {
			return f
		}
	}

	if base, ok := strings.CutPrefix(name, "no-"); ok {
		for _, b := range p.binders() {
			if f := b.find(base); f != nil && f.negatable {
				return f
			}
		}
	}

	return nil
}

func (p *parser) short(letter string) *FlagSpec {
	for _, b := range p.binders() {
		for _, f := range b.flags {
			if f.short != "" && f.short == letter {
				return f
			}
		}
	}

	return nil
}

// lookup finds the flag that a token starts with.
func (p *parser) lookup(token string) *FlagSpec {
	if text, ok := strings.CutPrefix(token, "--"); ok {
		name, _, _ := strings.Cut(text, "=")

		return p.long(name)
	}

	_, size := utf8.DecodeRuneInString(token[1:])

	return p.short(token[1 : 1+size])
}

// parse reads everything after the command's name.
func (p *parser) parse(tokens []string) {
	for i := 0; i < len(tokens); {
		switch token := tokens[i]; {
		case token == "--":
			p.ended = true

			if p.keepsAfter() {
				p.after = append(p.after, tokens[i+1:]...)
			} else {
				p.args = append(p.args, tokens[i+1:]...)
			}

			return
		case p.isFlag(token):
			i = p.flag(tokens, i)
		default:
			p.args = append(p.args, token)
			i++
		}
	}
}

// flag reads the flag at tokens[i] and returns the index after it.
func (p *parser) flag(tokens []string, i int) int {
	token := tokens[i]
	i++

	if text, ok := strings.CutPrefix(token, "--"); ok {
		name, value, hasValue := strings.Cut(text, "=")

		f := p.long(name)
		if f == nil {
			p.unknownFlag("--" + name)

			return i
		}

		if !f.hasName(name) {
			p.negate(f, name, hasValue)

			return i
		}

		f.typed = name
		if !slices.Contains(f.called, name) {
			f.called = append(f.called, name)
		}

		return p.use(f, value, hasValue, tokens, i)
	}

	for letters := token[1:]; letters != ""; {
		_, size := utf8.DecodeRuneInString(letters)
		letter := letters[:size]
		letters = letters[size:]

		f := p.short(letter)
		if f == nil {
			p.unknownFlag("-" + letter)

			return i
		}

		f.typed = ""

		value, hasEquals := strings.CutPrefix(letters, "=")
		if hasEquals || !f.isBool() && !f.count {
			return p.use(f, value, letters != "", tokens, i)
		}

		i = p.use(f, "", false, tokens, i)
	}

	return i
}

// use records one use of f. If f still needs a value it takes tokens[i].
func (p *parser) use(f *FlagSpec, value string, hasValue bool, tokens []string, i int) int {
	f.given = true

	switch {
	case hasValue:
		f.texts = append(f.texts, value)
		f.uses = 0
	case f.count:
		f.uses++
	case f.isBool():
		f.texts = append(f.texts, "true")
	case i >= len(tokens) || tokens[i] == "--" || p.names(tokens[i]):
		p.problems = append(p.problems, f.typedLabel()+" needs a value")
		f.broken = true

		if i >= len(tokens) {
			p.pending = f
		}
	default:
		f.texts = append(f.texts, tokens[i])
		i++
	}

	return i
}

// negate records a use of f's negative form, which takes no value.
func (p *parser) negate(f *FlagSpec, name string, hasValue bool) {
	f.given = true

	if base := strings.TrimPrefix(name, "no-"); !slices.Contains(f.called, base) {
		f.called = append(f.called, base)
	}

	if hasValue {
		p.problems = append(p.problems, "--"+name+" takes no value")
		f.broken = true

		return
	}

	f.texts = append(f.texts, "false")
}

func (p *parser) unknownFlag(label string) {
	p.unknown = true

	if p.misplaced != nil && p.misplaced(label) {
		p.problems = append(p.problems, fmt.Sprintf("put %s after the command name", label))

		return
	}

	problem := "unknown flag " + label

	if name, ok := strings.CutPrefix(label, "--"); ok {
		problem += didYouMean(name, p.flagNames(), func(name string) string { return "--" + name })
	}

	if p.keepsAfter() {
		problem += " (to pass it on, put it after --)"
	}

	p.problems = append(p.problems, problem)
}

// keepsAfter reports whether the command keeps the arguments after "--" apart.
func (p *parser) keepsAfter() bool { return p.own != nil && p.own.dashes != nil }

// flagNames lists the long names that a mistyped one may be mistaken for.
func (p *parser) flagNames() []string {
	var names []string

	for _, b := range p.binders() {
		for _, f := range b.flags {
			if f.hidden {
				continue
			}

			for _, name := range f.shownNames() {
				names = append(names, name)
				if f.negatable {
					names = append(names, "no-"+name)
				}
			}
		}
	}

	return names
}

// names reports whether all of a token is made of flags that exist. The token
// -hello is a value, not -h followed by a mistake.
func (p *parser) names(token string) bool {
	if !p.isFlag(token) {
		return false
	}

	if strings.HasPrefix(token, "--") {
		return p.lookup(token) != nil
	}

	for letters := token[1:]; letters != ""; {
		_, size := utf8.DecodeRuneInString(letters)

		f := p.short(letters[:size])
		if f == nil {
			return false
		}

		letters = letters[size:]
		if !f.isBool() && !f.count || strings.HasPrefix(letters, "=") {
			return true // the rest is the flag's value
		}
	}

	return true
}

// flagsOf lists the flags that a token uses, and whether a letter of it names none.
// After a known flag that takes a value, the rest of a cluster of short flags is that value.
func (p *parser) flagsOf(token string) ([]*FlagSpec, bool) {
	if strings.HasPrefix(token, "--") {
		if f := p.lookup(token); f != nil {
			return []*FlagSpec{f}, false
		}

		return nil, true
	}

	var flags []*FlagSpec

	unknown := false

	for letters := token[1:]; letters != ""; {
		_, size := utf8.DecodeRuneInString(letters)
		f := p.short(letters[:size])
		letters = letters[size:]

		if f == nil {
			unknown = true // a letter that only a command below knows; assume it takes no value

			continue
		}

		flags = append(flags, f)

		if strings.HasPrefix(letters, "=") || !f.isBool() && !f.count {
			break
		}
	}

	return flags, unknown
}
