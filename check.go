package sealeye

import (
	"errors"
	"fmt"
	"unicode/utf8"
)

// Check returns every mistake in the app's definition, such as two flags with
// the same name. It never runs a command. [Main] calls it at startup, and
// sealeyetest.Check calls it in a test.
func (a *App) Check() []error {
	if a.Name == "" {
		return []error{errors.New("app has no name")}
	}

	c := &checker{globals: &a.newGlobals().binder, hasConfig: a.Config != nil}
	c.flags(a.Name, c.globals.flags, nil)

	if a.builtins().Help.Long != "" {
		for _, node := range a.Commands {
			if info := node.describe(); info.name == helpCommand {
				c.addf(a.Name, "%q is a built-in command", helpCommand)
			}
		}
	}

	if a.Root != nil {
		if info := a.Root.describe(); info.bind == nil {
			c.addf(a.Name, "Root must be a command, not a group")
		} else {
			c.command(a.Name, info)
		}
	}

	c.children(a.Name, a.Commands)

	return c.errs
}

// Words that are commands although no Node has them. completeCommand is for the
// scripts that the completion command prints.
const (
	helpCommand     = "help"
	completeCommand = "__complete"
)

type checker struct {
	globals   *Binder
	hasConfig bool
	errs      []error
}

func (c *checker) addf(path, format string, args ...any) {
	c.errs = append(c.errs, fmt.Errorf(path+": "+format, args...))
}

func (c *checker) children(path string, nodes []Node) {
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
			c.children(childPath, info.children)
		} else {
			c.command(childPath, info)
		}
	}
}

func (c *checker) command(path string, info nodeInfo) {
	for _, problem := range info.problems {
		c.addf(path, "%s", problem)
	}

	b := info.bind().binder
	c.flags(path, b.flags, c.globals.flags)
	c.forms(path, b.forms)

	for _, f := range b.flags {
		if f.config != "" && !c.hasConfig {
			c.addf(path, "flag %s reads config key %q but the app has no config", f.label(), f.config)
		}
	}

	for _, names := range b.exclusive {
		for _, name := range names {
			if b.find(name) == nil {
				c.addf(path, "Exclusive names unknown flag --%s", name)
			}
		}
	}
}

func (c *checker) flags(path string, flags, builtin []*FlagSpec) {
	long, short := map[string]bool{}, map[string]*FlagSpec{}
	builtinLong, builtinShort := map[string]bool{}, map[string]bool{}

	for _, f := range builtin {
		builtinLong[f.name], builtinShort[f.short] = true, f.short != ""
	}

	for _, f := range flags {
		switch {
		case f.name == "":
			c.addf(path, "a flag has no name")

			continue
		case long[f.name]:
			c.addf(path, "flag %s is declared twice", f.label())
		case builtinLong[f.name]:
			c.addf(path, "flag %s clashes with a built-in flag", f.label())
		}

		long[f.name] = true

		switch {
		case f.short == "":
		case utf8.RuneCountInString(f.short) != 1:
			c.addf(path, "short flag %q must be one character", f.short)
		case short[f.short] != nil:
			c.addf(path, "short flag -%s is used by %s and %s", f.short, short[f.short].label(), f.label())
		case builtinShort[f.short]:
			c.addf(path, "short flag -%s of %s clashes with a built-in flag", f.short, f.label())
		default:
			short[f.short] = f
		}

		c.field(path, "flag "+f.label(), f.label(), f.field)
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
		if err := f.check(); err != nil {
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
		if f.name == name {
			return f
		}
	}

	return nil
}
