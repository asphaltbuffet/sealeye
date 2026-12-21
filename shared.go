package sealeye

import (
	"reflect"
	"slices"
)

// SharedFlags are flags that an [App] or a [Group] declares once for the
// commands under it. [Share] makes them.
type SharedFlags struct {
	typ   reflect.Type
	input func(b *Binder, target any)
}

// Share declares flags that fill a struct of type T. Set the result as the
// Shared of an [App] or a [Group]. A command under it receives the flags by
// embedding T in its input, and Sealeye fills that field before the command's
// own Input runs. A command that doesn't embed T rejects the flags.
//
// The flags work before and after the command's name. Rules, defaults, Env,
// Config and Suggest work as they do for a command's own flags. Like
// [Command.Input], input runs often and must do nothing else.
func Share[T any](input func(b *Binder, in *T)) *SharedFlags {
	return &SharedFlags{
		typ: reflect.TypeFor[T](),
		input: func(b *Binder, target any) {
			if in, ok := target.(*T); ok { // always, since typ is T
				input(b, in)
			}
		},
	}
}

// bind declares the shared flags in b, to fill target, a pointer to a T.
func (s *SharedFlags) bind(b *Binder, target any) {
	start := len(b.flags)
	s.input(b, target)

	for _, f := range b.flags[start:] {
		f.share = s
	}
}

// binder declares the flags on a value of their own. It reads the flags typed
// before the command is known.
func (s *SharedFlags) binder() *Binder {
	b := new(Binder)
	s.bind(b, reflect.New(s.typ).Interface())

	return b
}

// embedShares declares, in b, the flags of every share whose struct in embeds. It
// returns the embedded structs that it can't fill.
func embedShares(b *Binder, in reflect.Value, shares []*SharedFlags) []string {
	if in.Kind() != reflect.Struct {
		return nil
	}

	var problems []string

	for _, s := range shares {
		for _, f := range reflect.VisibleFields(in.Type()) {
			if !f.Anonymous {
				continue
			}

			if f.Type == reflect.PointerTo(s.typ) {
				name := s.typ.Name()
				problems = append(problems, "embeds *"+name+"; embed "+name+" to receive its shared flags")

				continue
			}

			if f.Type != s.typ {
				continue
			}

			v, err := in.FieldByIndexErr(f.Index)
			if err != nil || !v.CanInterface() {
				problems = append(
					problems,
					"cannot fill the embedded "+s.typ.String()+": export it, and embed it without a pointer",
				)

				continue
			}

			s.bind(b, v.Addr().Interface())
		}
	}

	return problems
}

// share puts a group's or the app's shared flags in scope for the rest of the line.
func (s *session) share(shared *SharedFlags) {
	if shared == nil {
		return
	}

	s.shares = append(s.shares, shared)
	s.parser.binders = append(s.parser.binders, shared.binder())
}

// adopt moves the shared flags typed before the command's name to the command,
// which rejects those it doesn't accept. Only the command's flags remain in
// the parser.
func (s *session) adopt() {
	own := s.call.binder

	// Before a command is entered, the parser holds the built-in flags and then
	// only the shared ones that are in scope.
	for _, b := range s.parser.binders[1:] {
		for _, f := range b.flags {
			if !f.given {
				continue
			}

			i := slices.IndexFunc(own.flags, func(g *FlagSpec) bool { return g.share == f.share && g.name == f.name })
			if i < 0 {
				s.parser.problems = append(s.parser.problems, "unknown flag "+f.label())

				continue
			}

			own.flags[i].takeUses(f)
		}
	}

	s.parser.binders = []*Binder{&s.globals.binder, own}
}

// allShares returns the shared flags of the app and of every group in it.
func (a *App) allShares() []*SharedFlags {
	var all []*SharedFlags

	var walk func(shared *SharedFlags, nodes Commands)

	walk = func(shared *SharedFlags, nodes Commands) {
		if shared != nil {
			all = append(all, shared)
		}

		for _, node := range nodes {
			if info := node.describe(); info.bind == nil {
				walk(info.shared, info.children)
			}
		}
	}
	walk(a.Shared, a.Commands.flat())

	return all
}

// strays returns the shared structs that an input of type in embeds although
// no share in scope fills them.
func strays(in reflect.Type, all, scope []*SharedFlags) []string {
	if in.Kind() != reflect.Struct {
		return nil
	}

	var problems []string

	for _, f := range reflect.VisibleFields(in) {
		for _, s := range all {
			if f.Anonymous && (f.Type == s.typ || f.Type == reflect.PointerTo(s.typ)) &&
				!slices.ContainsFunc(scope, func(in *SharedFlags) bool { return in.typ == s.typ }) {
				problems = append(
					problems,
					"embeds "+s.typ.String()+", but neither the app nor a group above shares it",
				)

				break
			}
		}
	}

	return problems
}
