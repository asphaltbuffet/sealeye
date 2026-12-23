package sealeye

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Invocation is everything one run takes from the outside.
type Invocation struct {
	Args           []string // without the program's name
	Env            map[string]string
	Stdin          io.Reader
	Stdout, Stderr io.Writer

	// Whether each stream is a terminal.
	StdinTTY, StdoutTTY, StderrTTY bool

	// Files reads and writes files, and Dir is the working directory that
	// relative paths are relative to. Without Files, no file can be read or
	// written.
	Files Files
	Dir   string

	// Size returns the terminal's columns and lines. Without it there is no
	// colour and no live progress display.
	Size func() (width, height int)

	// Source, if set, supplies settings instead of the app's config file,
	// unless the command line chooses a file.
	Source Source

	// Answer, if set, answers prompts in place of a person at a terminal.
	Answer func(question string) (answer string, ok bool)

	// Now, if set, tells the time in place of the clock, and Location is what
	// "local time" means for dates and days; nil means [time.Local]. Tests use
	// them to fix both.
	Now      func() time.Time
	Location *time.Location
}

// Resolve reads a command line and returns the command's input, converted and
// validated, without running the command. The value's type is the command's In.
func (a *App) Resolve(_ context.Context, inv Invocation) (any, error) {
	s := a.newSession(inv)
	s.parse()

	return s.resolve()
}

// parse reads the command line and settles the built-in flags.
func (s *session) parse() {
	s.route()
	s.globalProblems = s.fillFlags(&s.globals.binder)

	if problem := s.configClash(); problem != "" {
		s.globalProblems = append(s.globalProblems, problem)
	}
}

func (s *session) resolve() (any, error) {
	problems := slices.Clone(s.parser.problems)

	if s.call == nil {
		if len(problems) == 0 {
			problems = []string{s.path + " needs a command"}
		}

		return nil, &UsageError{Problems: append(problems, s.globalProblems...)}
	}

	if !s.parser.unknown {
		problems = append(problems, s.fillArgs()...)
	}

	problems = append(problems, s.fillAfterDashes()...)

	b := s.call.binder
	problems = append(problems, s.fillFlags(b)...)
	problems = append(problems, s.globalProblems...)

	if s.usesConfigFlag() && s.info.noConfig {
		problems = append(problems, noConfigMessage)
	}

	if s.globals.json && s.info.noResult && s.json() {
		problems = append(problems, noJSONMessage)
	}

	// Reading config can't help a command line that is already wrong.
	readConfig := len(problems) == 0
	if readConfig {
		found, err := s.fillFromConfig(b.flags)
		if err != nil {
			return nil, err
		}

		problems = found
	}

	problems = append(problems, s.unsetDefaults(b, readConfig)...)

	for _, f := range b.flags {
		if f.required && !f.set && (readConfig || f.config == "") {
			problems = append(problems, f.label()+" is required")
		}
	}

	problems = append(problems, relationProblems(b, readConfig)...)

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
			return fillForm(f, args, s.conv())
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

func fillForm(f form, args []string, c conv) []string {
	var problems []string

	for i, spec := range f {
		if i >= len(args) {
			break
		}

		texts := args[i : i+1]
		if spec.list {
			texts = args[i:]
		}

		if problem := spec.fill(c, spec.label(), texts, ""); problem != "" {
			problems = append(problems, problem)
		}
	}

	for i := len(args); i < len(f); i++ {
		if problem := f[i].checkDefault(c, f[i].label()); problem != "" {
			problems = append(problems, problem)
		}
	}

	return problems
}

// fillFlags fills flags from the command line and the environment.
func (s *session) fillFlags(b *Binder) []string {
	var problems []string

	for _, f := range b.flags {
		problem := ""
		f.set = f.given

		switch {
		case f.broken:
		case f.given:
			problem = f.fillGiven(s.conv())
		default:
			problem = s.fillFromEnv(f)
		}

		if problem != "" {
			problems = append(problems, problem)
		}
	}

	for _, r := range b.relations {
		if r.kind != kindExclusive {
			continue
		}

		var used []string

		for _, name := range r.names {
			if f := b.find(name); f != nil && f.given {
				used = append(used, f.label())
			}
		}

		if len(used) > 1 {
			problems = append(problems, joinLabels(used)+" cannot be used together")
		}
	}

	return problems
}

// fillGiven fills a flag from its uses on the command line.
func (f *FlagSpec) fillGiven(c conv) string {
	texts := f.texts

	if !repeats(f.target.Type()) && len(texts) > 1 {
		texts = texts[len(texts)-1:] // the last use wins
	}

	if f.count {
		total := f.uses

		if len(texts) > 0 {
			if problem := f.fill(c, f.typedLabel(), texts, ""); problem != "" {
				return problem
			}

			total += int(f.target.Int())
		}

		texts = []string{strconv.Itoa(total)}
	}

	return f.fill(c, f.typedLabel(), texts, "")
}

// fill stores texts in the field and checks them. It returns a problem, or "".
// origin says where the texts came from, unless that was the command line.
func (f field) fill(c conv, label string, texts []string, origin string) string {
	c.cli = origin == ""
	text := strings.Join(texts, ",")

	err := setValue(f.target, texts, c)
	if err == nil {
		err = f.check(c.files)
	}

	if v, ok := errors.AsType[*valueError](err); ok {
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

// flagWarnings lists the warnings for flags that the command line used by a
// deprecated name or in a deprecated way. A value from the environment or config
// never causes one.
func (s *session) flagWarnings() []string {
	var warnings []string

	for _, f := range s.call.binder.flags {
		if !f.given {
			continue
		}

		if f.deprecated != "" {
			warnings = append(warnings, fmt.Sprintf("flag %s is deprecated: %s", f.label(), f.deprecated))
		}

		for _, name := range f.called {
			if slices.Contains(f.olds, name) {
				warnings = append(warnings, fmt.Sprintf("flag --%s is now %s", name, f.label()))
			}
		}
	}

	return warnings
}

// relationProblems reports broken Together and AtLeastOne sets. Like Required, a
// set that has a flag with a config key waits until the config has been read.
func relationProblems(b *Binder, readConfig bool) []string {
	var problems []string

	count := func(names []string) (int, []string, bool) {
		set, waiting := 0, false

		var labels []string

		for _, name := range names {
			f := b.find(name)
			if f == nil {
				continue
			}

			labels = append(labels, f.label())
			waiting = waiting || !readConfig && f.config != ""

			if f.set {
				set++
			}
		}

		return set, labels, waiting
	}

	for _, r := range b.relations {
		set, labels, waiting := count(r.names)

		switch {
		case waiting:
		case r.kind == kindTogether && set > 0 && set < len(labels):
			problems = append(problems, joinLabels(labels)+" must be used together")
		case r.kind == kindAtLeastOne && set == 0:
			problems = append(problems, "at least one of "+joinLabels(labels)+" is required")
		}
	}

	return problems
}

// joinLabels writes labels as "--a, --b and --c".
func joinLabels(labels []string) string {
	if n := len(labels); n > 1 {
		return strings.Join(labels[:n-1], ", ") + " and " + labels[n-1]
	}

	return strings.Join(labels, "")
}

// fillAfterDashes fills the field that takes what follows "--".
func (s *session) fillAfterDashes() []string {
	d := s.call.binder.dashes
	if d == nil || len(s.parser.after) == 0 {
		return nil
	}

	if problem := d.fill(s.conv(), d.label(), s.parser.after, ""); problem != "" {
		return []string{problem}
	}

	return nil
}

// usesConfigFlag reports whether the command line has a flag that chooses or
// skips the config file.
func (s *session) usesConfigFlag() bool {
	g := s.globals

	return g.configFlag != nil && g.configFlag.given || g.noConfigFlag != nil && g.noConfigFlag.given
}

// configClash describes the mistake of both choosing and skipping the config
// file, or is empty.
func (s *session) configClash() string {
	g := s.globals
	if g.configFlag == nil || g.noConfigFlag == nil || !g.configFlag.given || !g.noConfigFlag.given {
		return ""
	}

	return joinLabels([]string{g.configFlag.label(), g.noConfigFlag.label()}) + " cannot be used together"
}

// checkDefault checks a default that nothing replaced. App.Check does this too,
// but without files, so only now can a rule that looks at the disk see it.
func (f field) checkDefault(c conv, label string) string {
	if f.def == "" || c.files == nil {
		return ""
	}

	err := f.check(c.files)
	if err == nil {
		return ""
	}

	text := f.def
	if !isNumber(text) {
		text = strconv.Quote(text)
	}

	return label + " " + text + " (from default) " + err.Error()
}

// checkUnsetDefault is checkDefault for a flag that no source gave a value.
func (f *FlagSpec) checkUnsetDefault(c conv) string {
	if f.set {
		return ""
	}

	return f.checkDefault(c, f.label())
}

// unsetDefaults checks the defaults of the flags that no source gave a value,
// once the command line and config are known to be sound.
func (s *session) unsetDefaults(b *Binder, ready bool) []string {
	var problems []string

	if !ready {
		return nil
	}

	for _, f := range b.flags {
		if problem := f.checkUnsetDefault(s.conv()); problem != "" {
			problems = append(problems, problem)
		}
	}

	return problems
}
