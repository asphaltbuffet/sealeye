package sealeye

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"unicode/utf8"
)

// Check returns every mistake in the app's definition, such as two flags with
// the same name. It never runs a command. [Main] calls it at startup, and
// sealeyetest.Check calls it in a test.
func (a *App) Check() []error {
	if a.Name == "" {
		return []error{errors.New("app has no name")}
	}

	c := &checker{globals: &a.newGlobals().binder, hasConfig: a.Config != nil, allShares: a.allShares()}
	c.flags(a.Name, c.globals.flags, nil)

	shared := c.share(a.Name, a.Shared, scope{})

	c.builtinCommands(a)

	if a.Root != nil {
		if info := a.Root.describe(); info.bind == nil {
			c.addf(a.Name, "Root must be a command, not a group")
		} else {
			c.command(a.Name, info, shared)
		}
	}

	c.children(a.Name, a.Commands, shared)

	return c.errs
}

// Words that are commands although no app declares them. completeCommand is for the
// scripts that the completion command prints.
const (
	helpCommand     = "help"
	completeCommand = "__complete"
)

type checker struct {
	allShares []*SharedFlags
	globals   *Binder
	hasConfig bool
	errs      []error
}

func (c *checker) addf(path, format string, args ...any) {
	c.errs = append(c.errs, fmt.Errorf(path+": "+format, args...))
}

func (c *checker) children(path string, nodes Commands, outer scope) {
	nodes = c.unwrap(path, nodes, nil)
	owners := map[string]string{}

	for _, node := range nodes {
		info := node.describe()
		if info.name == "" {
			c.addf(path, "command has no name")

			continue
		}

		for _, name := range append([]string{info.name}, info.aliases...) {
			if owner, taken := owners[name]; taken {
				c.addf(path, "%q names both %s and %s", name, owner, info.name)
			}

			owners[name] = info.name
		}

		childPath := path + " " + info.name
		if info.bind == nil {
			inner := c.share(childPath, info.shared, outer)

			c.defaultCommand(childPath, info, inner)
			c.children(childPath, info.layout, inner)
		} else {
			c.command(childPath, info, outer)
		}
	}
}

// scope is the shared flags that reach a command.
type scope struct {
	shares []*SharedFlags
	flags  []*FlagSpec
}

// share checks the shared flags of the app or a group, and returns the scope
// of the commands under it.
func (c *checker) share(path string, shared *SharedFlags, outer scope) scope {
	if shared == nil {
		return outer
	}

	b := shared.binder()
	c.flags(path, b.flags, slices.Concat(c.globals.flags, outer.flags))
	c.configKeys(path, b.flags)

	if len(b.forms) > 0 {
		c.addf(path, "shared flags cannot take arguments")
	}

	return scope{
		shares: append(slices.Clip(outer.shares), shared),
		flags:  slices.Concat(outer.flags, b.flags),
	}
}

func (c *checker) command(path string, info nodeInfo, shared scope) {
	for _, problem := range info.problems {
		c.addf(path, "%s", problem)
	}

	call := info.bind(shared.shares)
	call.problems = append(call.problems, strays(reflect.TypeOf(call.input()), c.allShares, shared.shares)...)

	for _, problem := range call.problems {
		c.addf(path, "%s", problem)
	}

	// The shared flags were checked where they were declared.
	b := call.binder
	own := slices.DeleteFunc(slices.Clone(b.flags), func(f *FlagSpec) bool { return f.share != nil })
	c.flags(path, own, slices.Concat(c.globals.flags, shared.flags))
	c.forms(path, b.forms)
	c.configKeys(path, own)

	c.relations(path, b)
}

// relations checks the flag names in Exclusive, Together and AtLeastOne.
func (c *checker) relations(path string, b *Binder) {
	for _, r := range b.relations {
		if len(r.names) < 2 && r.kind != kindExclusive {
			c.addf(path, "%s needs at least two flags", r.kind)
		}

		for _, name := range r.names {
			if b.find(name) == nil {
				c.addf(path, "%s names unknown flag --%s", r.kind, name)
			}
		}
	}
}

func (c *checker) configKeys(path string, flags []*FlagSpec) {
	for _, f := range flags {
		if f.config != "" && !c.hasConfig {
			c.addf(path, "flag %s reads config key %q but the app has no config", f.label(), f.config)
		}
	}
}

// flags checks flags declared together, and that none clashes with the taken
// ones: built-in or shared.
func (c *checker) flags(path string, flags, taken []*FlagSpec) {
	long, short := map[string]bool{}, map[string]*FlagSpec{}
	takenLong, takenShort := map[string]*FlagSpec{}, map[string]*FlagSpec{}

	for _, f := range taken {
		for _, name := range f.longNames() {
			takenLong[name] = f
		}

		if f.short != "" {
			takenShort[f.short] = f
		}
	}

	for _, f := range flags {
		if f.name == "" {
			c.addf(path, "a flag has no name")

			continue
		}

		c.longNames(path, f, long, takenLong)

		switch {
		case f.short == "":
		case utf8.RuneCountInString(f.short) != 1:
			c.addf(path, "short flag %q must be one character", f.short)
		case short[f.short] != nil:
			c.addf(path, "short flag -%s is used by %s and %s", f.short, short[f.short].label(), f.label())
		case takenShort[f.short] != nil:
			c.addf(path, "short flag -%s of %s clashes with %s", f.short, f.label(), clashOwner(takenShort[f.short]))
		default:
			short[f.short] = f
		}

		if f.negatable && !f.isBool() {
			c.addf(path, "flag %s is negatable but not boolean", f.label())
		}

		if f.placeholder != "" && (f.count || f.isBool()) {
			c.addf(path, "flag %s has a placeholder but takes no value", f.label())
		}

		c.field(path, "flag "+f.label(), f.label(), f.field)
	}

	c.negatives(path, flags, taken)
}

// longNames checks a flag's name, aliases and old names against the flags declared
// with it and the taken ones.
func (c *checker) longNames(path string, f *FlagSpec, long map[string]bool, taken map[string]*FlagSpec) {
	for _, name := range f.longNames() {
		switch {
		case name == "":
			c.addf(path, "flag %s has an empty alias", f.label())
		case long[name]:
			c.addf(path, "flag %s is declared twice", "--"+name)
		case taken[name] != nil:
			c.addf(path, "flag %s clashes with %s", "--"+name, clashOwner(taken[name]))
		}

		long[name] = true
	}
}

// negatives reports a declared flag named like the negative form of another.
// At least one of the two is among flags; the taken ones were checked where
// they were declared.
func (c *checker) negatives(path string, flags, taken []*FlagSpec) {
	all := slices.Concat(taken, flags)
	byName := map[string]*FlagSpec{}

	for _, f := range all {
		for _, name := range f.longNames() {
			if byName[name] == nil {
				byName[name] = f
			}
		}
	}

	for _, f := range all {
		if !f.negatable {
			continue
		}

		for _, name := range f.longNames() {
			g := byName["no-"+name]
			if g != nil && (slices.Contains(flags, f) || slices.Contains(flags, g)) {
				c.addf(path, "flag --no-%s clashes with the negative form of --%s", name, name)
			}
		}
	}
}

func (c *checker) forms(path string, forms []form) {
	for i, f := range forms {
		for j, a := range f {
			if j > 0 && (f[j-1].list || f[j-1].optional && !a.optional) {
				c.addf(path, "%s cannot follow %s", a.label(), f[j-1].label())
			}

			c.field(path, "argument "+a.label(), a.label(), a.field)
		}

		for _, other := range forms[:i] {
			if overlap(other, f) {
				c.addf(path, "argument shapes %s and %s accept the same number of arguments", other.usage(), f.usage())
			}
		}
	}
}

func (c *checker) field(path, kind, label string, f field) {
	if t := f.target.Type(); !supported(t) {
		c.addf(path, "%s has unsupported type %v", kind, t)

		return
	}

	if f.files && f.suggest != nil {
		c.addf(path, "%s has both Suggest and Files", kind)
	}

	if f.def != "" {
		if err := f.check(nil); err != nil {
			c.addf(path, "default for %s %w", label, err)
		}
	}
}

func overlap(a, b form) bool {
	aLeast, aMost := a.limits()
	bLeast, bMost := b.limits()

	return (bMost < 0 || aLeast <= bMost) && (aMost < 0 || bLeast <= aMost)
}

func (b *Binder) find(name string) *FlagSpec {
	for _, f := range b.flags {
		if f.hasName(name) {
			return f
		}
	}

	return nil
}

// clashOwner says what declared a flag that another one clashes with.
func clashOwner(f *FlagSpec) string {
	if f.share != nil {
		return "a shared flag"
	}

	return "a built-in flag"
}

// unwrap returns the commands with the contents of sections in their place, and
// reports sections that have no title or lie inside another section.
func (c *checker) unwrap(path string, nodes Commands, within *section) Commands {
	var all Commands

	for _, node := range nodes {
		s := node.describe().section
		if s == nil {
			all = append(all, node)

			continue
		}

		if s.title == "" {
			c.addf(path, "section has no title")
		}

		if within != nil {
			c.addf(path, "section %q is inside section %q", s.title, within.title)
		}

		all = append(all, c.unwrap(path, s.nodes, s)...)
	}

	return all
}

// defaultCommand checks that a group's default is a command that a bare run can use.
func (c *checker) defaultCommand(path string, group nodeInfo, inner scope) {
	name := group.defaultName
	if name == "" {
		return
	}

	i := slices.IndexFunc(group.children, func(n CommandOrGroup) bool { return n.describe().name == name })
	if i < 0 {
		c.addf(path, "default %q is not a command of the group", name)

		return
	}

	child := group.children[i].describe()

	switch {
	case child.bind == nil:
		c.addf(path, "default %q is a group, not a command", name)
	case child.hidden:
		c.addf(path, "default %q is hidden", name)
	default:
		b := child.bind(inner.shares).binder
		if b.dashes != nil || slices.ContainsFunc(b.forms, func(f form) bool { return len(f) > 0 }) {
			c.addf(path, "default %q takes arguments", name)
		}
	}
}
