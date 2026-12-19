package sealeye

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Invocation is everything one run takes from the outside.
type Invocation struct {
	Args           []string // without the program's name
	Env            map[string]string
	Stdin          io.Reader
	Stdout, Stderr io.Writer

	// Whether each stream is a terminal.
	StdinTTY, StdoutTTY, StderrTTY bool
}

// Resolve reads a command line and returns the command's input, converted and
// validated, without running the command. The value's type is the command's In.
func (a *App) Resolve(_ context.Context, inv Invocation) (any, error) {
	s := a.newSession(inv)
	s.route()

	return s.resolve()
}

func (s *session) resolve() (any, error) {
	problems := s.parser.problems

	if s.call == nil {
		if len(problems) == 0 {
			problems = []string{s.path + " needs a command"}
		}

		return nil, &UsageError{Problems: append(problems, s.fillFlags(&s.globals.binder)...)}
	}

	if !s.parser.unknown {
		problems = append(problems, s.fillArgs()...)
	}

	problems = append(problems, s.fillFlags(s.call.binder)...)
	problems = append(problems, s.fillFlags(&s.globals.binder)...)

	if len(problems) > 0 {
		return nil, &UsageError{Problems: problems}
	}

	if err := s.call.validate(); err != nil {
		if _, ok := errors.AsType[*UsageError](err); ok {
			return nil, err
		}

		return nil, &UsageError{Problems: []string{err.Error()}}
	}

	return s.call.input(), nil
}

// fillArgs picks the argument shape by count and fills it.
func (s *session) fillArgs() []string {
	args, forms := s.parser.args, s.call.binder.forms
	if len(forms) == 0 {
		forms = []form{nil}
	}

	for _, f := range forms {
		if f.accepts(len(args)) {
			return fillForm(f, args)
		}
	}

	if len(forms) > 1 {
		shapes := make([]string, len(forms))
		for i, f := range forms {
			shapes[i] = f.usage()
		}

		noun := "arguments"
		if len(args) == 1 {
			noun = "argument"
		}

		return []string{fmt.Sprintf("expected %s, got %d %s", strings.Join(shapes, " or "), len(args), noun)}
	}

	var problems []string

	only := forms[0]
	for i := len(args); i < len(only); i++ {
		if !only[i].optional {
			problems = append(problems, "missing argument "+only[i].label())
		}
	}

	for i := len(only); i < len(args); i++ {
		problems = append(problems, fmt.Sprintf("unexpected argument %q", args[i]))
	}

	return problems
}

func fillForm(f form, args []string) []string {
	var problems []string

	for i, spec := range f {
		if i >= len(args) {
			break
		}

		texts := args[i : i+1]
		if spec.list {
			texts = args[i:]
		}

		if problem := spec.fill(spec.label(), texts, ""); problem != "" {
			problems = append(problems, problem)
		}
	}

	return problems
}

func (s *session) fillFlags(b *Binder) []string {
	var problems []string

	for _, f := range b.flags {
		if problem := s.fillFlag(f); problem != "" {
			problems = append(problems, problem)
		}
	}

	for _, names := range b.exclusive {
		var used []string

		for _, name := range names {
			if f := b.find(name); f != nil && f.given {
				used = append(used, f.label())
			}
		}

		if n := len(used); n > 1 {
			problems = append(problems,
				strings.Join(used[:n-1], ", ")+" and "+used[n-1]+" cannot be used together")
		}
	}

	return problems
}

func (s *session) fillFlag(f *FlagSpec) string {
	switch {
	case f.broken:
		return ""
	case !f.given && f.required:
		return f.label() + " is required"
	case !f.given:
		return ""
	}

	texts := f.texts

	if f.count {
		total := f.uses

		if len(texts) > 0 {
			if problem := f.fill(f.label(), texts[len(texts)-1:], ""); problem != "" {
				return problem
			}

			total += int(f.target.Int())
		}

		texts = []string{strconv.Itoa(total)}
	} else if !isList(f.target.Type()) {
		texts = texts[len(texts)-1:]
	}

	return f.fill(f.label(), texts, "")
}

// fill stores texts in the field and checks them. It returns a problem, or "".
// origin says where the texts came from, unless that was the command line.
func (f field) fill(label string, texts []string, origin string) string {
	text := strings.Join(texts, ",")

	err := setValue(f.target, texts)
	if err == nil {
		err = f.check()
	} else if v, ok := errors.AsType[*valueError](err); ok {
		text = v.text
	}

	if err == nil {
		return ""
	}

	if !isNumber(text) {
		text = strconv.Quote(text)
	}

	if origin != "" {
		text += " (from " + origin + ")"
	}

	return label + " " + text + " " + err.Error()
}

func isNumber(text string) bool {
	_, err := strconv.ParseFloat(text, 64)

	return err == nil && strings.ContainsAny(text, "0123456789")
}
