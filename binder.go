package sealeye

import (
	"cmp"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Binder declares which flags and arguments fill a command's input.
type Binder struct {
	flags     []*FlagSpec
	forms     []form
	relations []relation
	dashes    *ArgSpec // takes what follows "--"; nil if the command has none
}

// relationKind says how the flags of a relation depend on each other. Its value
// is the name of the method that declares it.
type relationKind string

const (
	kindExclusive  relationKind = "Exclusive"
	kindTogether   relationKind = "Together"
	kindAtLeastOne relationKind = "AtLeastOne"
)

// relation is a set of flags, by name, that depend on each other.
type relation struct {
	kind  relationKind
	names []string
}

// field is a typed place for a value, with its rules and default.
type field struct {
	target  reflect.Value
	check   func(Files) error // runs the rules against the current value; Files may be nil
	choices []string
	def     string // the default as text; empty if the default is the zero value

	suggest SuggestFunc // values known only at run time
	files   bool        // the value names a file
}

// FlagSpec describes one flag. Its methods return it, so calls can be chained.
type FlagSpec struct {
	field
	lineUse

	name, short, help string
	env               []string
	config            string
	required          bool
	hidden            bool
	count             bool
	negatable         bool         // --no-name turns it off
	placeholder       string       // names the value in help
	share             *SharedFlags // the shared flags that declared it; nil for a command's own
	aliases           []string     // other names, shown in help
	olds              []string     // former names, which work but warn and stay out of help
	deprecated        string       // using the flag warns with this text

	set bool // filled from the command line, environment or config
}

// lineUse is what the command line said about one flag. The parser fills it, and
// a shared flag typed before the command's name hands it over whole, so a new
// field needs no other change.
type lineUse struct {
	given  bool // used on the command line
	broken bool // used without the value it needs

	uses  int      // for a counted flag, times used without a value
	texts []string // values from the command line

	typed  string   // the long name of the last use, if it was typed; empty for a short name
	called []string // every long name typed, once each
}

func (u lineUse) clone() lineUse {
	u.texts, u.called = slices.Clone(u.texts), slices.Clone(u.called)

	return u
}

// ArgSpec describes one argument.
type ArgSpec struct {
	field

	name, help string
	list       bool
	optional   bool
}

type form []ArgSpec

// Flag declares a flag that fills p. The current value of *p is its default.
// short is a single character, or empty for none.
//
// Supported types are strings, booleans, numbers, [time.Duration] (which also
// reads days and weeks), [time.Time] (which reads dates), [Bytes] (which reads
// sizes such as 10MB), types with
// an UnmarshalText method, and pointers to, slices of or maps from strings to
// those. A pointer stays nil when nothing sets it. A slice or map flag can be
// repeated, and its first use replaces the default. Each use of a map flag adds
// one entry, as in --label env=prod.
func (b *Binder) Flag[T any](p *T, name, short, help string, rules ...Rule[T]) *FlagSpec {
	f := &FlagSpec{field: newField(p, rules), name: name, short: short, help: help}
	b.flags = append(b.flags, f)

	return f
}

// Count declares a flag that counts its uses, so -vvv sets 3. It also accepts
// a number, as in --verbose=3.
func (b *Binder) Count(p *int, name, short, help string) *FlagSpec {
	f := b.Flag(p, name, short, help)
	f.count = true

	return f
}

// Exclusive declares that at most one of the named flags may be used on one
// command line.
func (b *Binder) Exclusive(names ...string) {
	b.relations = append(b.relations, relation{kindExclusive, names})
}

// Together declares that either all of the named flags are set or none is. A value
// from the environment or config counts, a default doesn't.
func (b *Binder) Together(names ...string) {
	b.relations = append(b.relations, relation{kindTogether, names})
}

// AtLeastOne declares that one or more of the named flags must be set. A value
// from the environment or config counts, a default doesn't.
func (b *Binder) AtLeastOne(names ...string) {
	b.relations = append(b.relations, relation{kindAtLeastOne, names})
}

// Form declares the arguments the command takes. Call it once for each accepted
// shape. Shapes are told apart by how many arguments they take. A command that
// never calls Form takes no arguments.
func (b *Binder) Form(args ...ArgSpec) {
	b.forms = append(b.forms, args)
}

// AfterDashes declares a field for the arguments after "--". They are kept as
// typed, in order, and are not matched against the shapes from [Binder.Form]. Use
// it for a command that starts another program. A command without it treats
// "--" as the end of its flags, and what follows as ordinary arguments.
func (b *Binder) AfterDashes(p *[]string, name string) {
	spec := Arg(p, name)
	spec.list = true
	b.dashes = &spec
}

// Env names environment variables that fill the flag when it isn't on the
// command line. The first one that is set and not empty is used. For a slice
// the value is split at commas.
func (f *FlagSpec) Env(names ...string) *FlagSpec {
	f.env = append(f.env, names...)

	return f
}

// Config names the config key that fills the flag when neither the command line
// nor the environment does.
func (f *FlagSpec) Config(key string) *FlagSpec {
	f.config = key

	return f
}

// Required rejects a command line where no source sets the flag.
func (f *FlagSpec) Required() *FlagSpec {
	f.required = true

	return f
}

// Alias gives the flag another long name, which help shows beside the first.
func (f *FlagSpec) Alias(names ...string) *FlagSpec {
	f.aliases = append(f.aliases, names...)

	return f
}

// Deprecated lets the flag work, but warns whenever the command line uses it. The
// text says what to use instead. A deprecated flag is left out of completion.
func (f *FlagSpec) Deprecated(text string) *FlagSpec {
	f.deprecated = text

	return f
}

// Renamed gives a name that the flag had before. It still works on the command
// line, but warns and names the current one. Help and completion leave it out.
func (f *FlagSpec) Renamed(old string) *FlagSpec {
	f.olds = append(f.olds, old)

	return f
}

// Hidden leaves the flag out of help.
func (f *FlagSpec) Hidden() *FlagSpec {
	f.hidden = true

	return f
}

// Placeholder names the flag's value in help, such as DATE in --when DATE. Without
// it, help names the type of the field.
func (f *FlagSpec) Placeholder(name string) *FlagSpec {
	f.placeholder = name

	return f
}

// Negatable lets a boolean flag be turned off with --no-name as well as
// --name=false. If both forms are used, the last one wins.
func (f *FlagSpec) Negatable() *FlagSpec {
	f.negatable = true

	return f
}

// Suggest sets a function that returns values for the flag, for a shell to offer
// when the user presses Tab. Use it for values that are only known at run time;
// those of [OneOf] are offered without it.
//
// The function runs at every press of Tab, so it should be fast. The input holds
// what is on the line so far, but nothing from the config file. Use [IO.Source]
// for values that come from there. If it fails, nothing is offered.
func (f *FlagSpec) Suggest(fn SuggestFunc) *FlagSpec {
	f.suggest = fn

	return f
}

// Files lets a shell offer file names for the flag.
func (f *FlagSpec) Files() *FlagSpec {
	f.files = true

	return f
}

// Arg describes one argument that fills p.
func Arg[T any](p *T, name string, rules ...Rule[T]) ArgSpec {
	return ArgSpec{field: newField(p, rules), name: name}
}

// Args describes an argument that takes one or more values. It must come last.
// The rules check each value.
func Args[T any](p *[]T, name string, rules ...Rule[T]) ArgSpec {
	return ArgSpec{field: newField(p, []Rule[[]T]{Each(rules...)}), name: name, list: true}
}

// Optional lets the argument be left out.
func (a ArgSpec) Optional() ArgSpec {
	a.optional = true

	return a
}

// Help sets the argument's help text.
func (a ArgSpec) Help(text string) ArgSpec {
	a.help = text

	return a
}

// Suggest is like [FlagSpec.Suggest].
func (a ArgSpec) Suggest(fn SuggestFunc) ArgSpec {
	a.suggest = fn

	return a
}

// Files lets a shell offer file names for the argument.
func (a ArgSpec) Files() ArgSpec {
	a.files = true

	return a
}

func newField[T any](p *T, rules []Rule[T]) field {
	f := field{
		target:  reflect.ValueOf(p).Elem(),
		check:   func(files Files) error { return checkAll(rules, *p, files) },
		choices: allChoices(rules),
	}

	if !f.target.IsZero() {
		f.def = formatValue(f.target)
	}

	return f
}

func formatValue(v reflect.Value) string {
	switch {
	case isMap(v.Type()):
		keys := v.MapKeys()
		slices.SortFunc(
			keys,
			func(a, b reflect.Value) int { return cmp.Compare(a.String(), b.String()) },
		) // a fixed order

		entries := make([]string, len(keys))
		for i, k := range keys {
			entries[i] = k.String() + "=" + formatValue(v.MapIndex(k))
		}

		return strings.Join(entries, ",")
	case isList(v.Type()):
		texts := make([]string, v.Len())
		for i := range texts {
			texts[i] = formatValue(v.Index(i))
		}

		return strings.Join(texts, ",")
	case v.Kind() == reflect.Pointer:
		return formatValue(v.Elem())
	case v.Type() == reflect.TypeFor[time.Time]():
		t, _ := reflect.TypeAssert[time.Time](v)

		return formatTime(t)
	case v.Type() == reflect.TypeFor[time.Duration]():
		return formatDuration(time.Duration(v.Int()))
	case v.Type() == reflect.TypeFor[Bytes]():
		return Bytes(v.Int()).String()
	default:
		return fmt.Sprint(v.Interface())
	}
}

// label is how messages and help refer to a flag.
func (f *FlagSpec) label() string { return "--" + f.name }

// typedLabel is the flag as the last command line typed it, which may be an
// alias or an old name. Without a command line it is the same as label.
func (f *FlagSpec) typedLabel() string {
	if f.typed != "" {
		return "--" + f.typed
	}

	return f.label()
}

// hasName reports whether name is the flag's long name, an alias or an old name.
func (f *FlagSpec) hasName(name string) bool {
	return name == f.name || slices.Contains(f.aliases, name) || slices.Contains(f.olds, name)
}

// shownNames lists the long names that help and completion offer: the name and
// the aliases.
func (f *FlagSpec) shownNames() []string {
	return slices.Concat([]string{f.name}, f.aliases)
}

// longNames lists every long name that the flag answers to.
func (f *FlagSpec) longNames() []string {
	return slices.Concat([]string{f.name}, f.aliases, f.olds)
}

// isBool reports whether the value is true or false. Such a flag needs no value.
func (f field) isBool() bool {
	t := f.target.Type()
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	return t.Kind() == reflect.Bool && !unmarshals(t)
}

func (a ArgSpec) label() string { return "<" + a.name + ">" }

// usage is the argument as shown in a usage line.
func (a ArgSpec) usage() string {
	text := a.label()
	if a.list {
		text += "..."
	}

	if a.optional {
		text = "[" + text + "]"
	}

	return text
}

func (f form) usage() string {
	if len(f) == 0 {
		return "(none)"
	}

	parts := make([]string, len(f))
	for i, a := range f {
		parts[i] = a.usage()
	}

	return strings.Join(parts, " ")
}

// limits returns how many arguments the shape takes. most is -1 for no limit.
func (f form) limits() (int, int) {
	least, most := 0, len(f)

	for _, a := range f {
		if !a.optional {
			least++
		}

		if a.list {
			most = -1
		}
	}

	return least, most
}

func (f form) accepts(n int) bool {
	least, most := f.limits()

	return n >= least && (most < 0 || n <= most)
}

// quietLevel is the value of --quiet. Scripts may set it with true or false.
type quietLevel int

func (q *quietLevel) UnmarshalText(text []byte) error {
	if b, err := strconv.ParseBool(string(text)); err == nil {
		*q = 0
		if b {
			*q = 1
		}

		return nil
	}

	n, err := strconv.Atoi(string(text))
	if err != nil || n < 0 {
		return errors.New("must be 0, 1, 2, true or false")
	}

	*q = quietLevel(n)

	return nil
}

// globals holds the built-in flags of one run.
type globals struct {
	help, version, json, plain bool
	quiet                      quietLevel
	configPath                 string

	binder                Binder
	helpFlag, versionFlag *FlagSpec
	quietFlag, jsonFlag   *FlagSpec
	configFlag            *FlagSpec
	noConfigFlag          *FlagSpec
	noConfig              bool
}

func (a *App) builtins() Builtins {
	if a.Builtins != nil {
		return *a.Builtins
	}

	return DefaultBuiltins()
}

func (a *App) newGlobals() *globals {
	g, names := new(globals), a.builtins()

	env := func(f *FlagSpec, name string) {
		if a.EnvPrefix != "" {
			f.Env(a.EnvPrefix + "_" + name)
		}
	}

	if n := names.Help; n != (FlagName{}) {
		g.helpFlag = g.binder.Flag(&g.help, n.Long, n.Short, "show help")
	}

	if n := names.JSON; n != (FlagName{}) {
		g.jsonFlag = g.binder.Flag(&g.json, n.Long, n.Short, "print the result as JSON")
		env(g.jsonFlag, "JSON")
	}

	if n := names.Plain; n != (FlagName{}) {
		env(g.binder.Flag(&g.plain, n.Long, n.Short, "turn off animation and colour"), "PLAIN")
	}

	if n := names.Quiet; n != (FlagName{}) {
		g.quietFlag = g.binder.Flag(&g.quiet, n.Long, n.Short, "show less; repeat to show only errors")
		g.quietFlag.count = true
		env(g.quietFlag, "QUIET")
	}

	if c := a.Config; c != nil && c.Flag != "" {
		g.configFlag = g.binder.Flag(&g.configPath, c.Flag, c.Short, c.Help).Files()
	}

	if n := names.NoConfig; n != (FlagName{}) && a.Config != nil {
		g.noConfigFlag = g.binder.Flag(&g.noConfig, n.Long, n.Short, "do not read the config file")
		env(g.noConfigFlag, "NO_CONFIG")
	}

	if n := names.Version; n != (FlagName{}) {
		g.versionFlag = g.binder.Flag(&g.version, n.Long, n.Short, "show the version")
	}

	return g
}

// takeUses gives f what the command line said to other, the same flag declared
// on another value.
func (f *FlagSpec) takeUses(other *FlagSpec) {
	f.lineUse = other.lineUse.clone()
}
