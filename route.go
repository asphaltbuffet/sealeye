package sealeye

import (
	"fmt"
	"slices"
	"strconv"
	"sync"
	"time"
)

// session is one run of an app. Everything a run changes lives here.
type session struct {
	app     *App
	inv     Invocation
	globals *globals
	parser  *parser
	display *display

	// The command or group the arguments lead to, and the shared flags in scope there.
	path       string
	shares     []*SharedFlags
	info       nodeInfo
	call       *call // nil for a group
	deprecated []string
	wantHelp   bool // the help command was used

	globalProblems []string               // mistakes in the built-in flags
	source         func() (Source, error) // opens the config at most once
	now            func() time.Time       // the run's one "now"
}

func (a *App) newSession(inv Invocation) *session {
	s := &session{app: a, inv: inv, globals: a.newGlobals(), path: a.Name}
	s.display = &display{session: s}
	s.parser = &parser{builtin: &s.globals.binder}
	s.source = sync.OnceValues(s.openSource)
	s.now = sync.OnceValue(s.readClock)
	s.info = nodeInfo{name: a.Name, short: a.Short, long: a.Long, children: a.nodes(), layout: a.layout()}
	s.share(a.Shared)

	return s
}

// route finds the command and reads its flags and arguments.
func (s *session) route() {
	tokens := s.inv.Args

	for i := 0; i < len(tokens); {
		token := tokens[i]
		isFlag := token != "--" && s.parser.isFlag(token)

		if isFlag && s.parser.lookup(token) != nil {
			i = s.parser.flag(tokens, i)

			continue
		}

		if !isFlag {
			if child, ok := findNode(s.info.children, token); ok {
				i++

				s.enter(s.path+" "+child.name, child)

				if s.call != nil {
					s.parser.parse(tokens[i:])

					return
				}

				continue
			}

			if token == helpCommand && s.atTop() && s.app.builtins().Help.Long != "" {
				s.help(tokens[i+1:])

				return
			}
		}

		s.leftover(tokens[i:], isFlag)

		return
	}

	if s.atTop() && s.app.Root != nil {
		s.enter(s.path, s.app.Root.describe())
	}
}

// leftover handles tokens that don't name a command.
func (s *session) leftover(tokens []string, isFlag bool) {
	siblings := s.info.children
	shares := s.shares
	s.parser.misplaced = func(label string) bool { return anyAccepts(siblings, label, shares) }

	if s.atTop() && s.app.Root != nil {
		s.enter(s.path, s.app.Root.describe())
		s.parser.parse(tokens)

		return
	}

	if isFlag {
		s.parser.flag(tokens, 0)
	} else {
		s.unknownCommand(tokens[0])
	}

	// Only the first mistake is worth reporting, but --help still counts.
	rest := &parser{builtin: s.parser.builtin, shared: s.parser.shared, own: s.parser.own}
	rest.parse(tokens[1:])
}

func (s *session) unknownCommand(name string) {
	problem := fmt.Sprintf("unknown command %q for %q", name, s.path)

	var names []string

	for _, node := range s.info.children {
		if info := node.describe(); !info.hidden {
			names = append(append(names, info.name), info.aliases...)
		}
	}

	problem += didYouMean(name, names, strconv.Quote)

	s.parser.problems = append(s.parser.problems, problem)
}

// help follows the names after "help".
func (s *session) help(names []string) {
	s.wantHelp = true

	for i, name := range names {
		if s.parser.isFlag(name) {
			s.parser.parse(names[i:])

			return
		}

		child, ok := findNode(s.info.children, name)
		if !ok {
			s.unknownCommand(name)

			return
		}

		s.enter(s.path+" "+child.name, child)
	}
}

func (s *session) enter(path string, info nodeInfo) {
	s.path, s.info = path, info

	if info.deprecated != "" {
		s.deprecated = append(s.deprecated, fmt.Sprintf("%q is deprecated: %s", info.name, info.deprecated))
	}

	s.share(info.shared)

	if info.bind != nil {
		s.call = info.bind(s.shares)
		s.adopt()
	}
}

func (s *session) atTop() bool { return s.path == s.app.Name }

func findNode(nodes Commands, name string) (nodeInfo, bool) {
	for _, node := range nodes {
		if info := node.describe(); name != "" && (info.name == name || slices.Contains(info.aliases, name)) {
			return info, true
		}
	}

	return nodeInfo{}, false
}

// anyAccepts reports whether any command under nodes declares the flag.
func anyAccepts(nodes Commands, label string, shares []*SharedFlags) bool {
	return slices.ContainsFunc(nodes, func(node CommandOrGroup) bool {
		info := node.describe()

		inner := shares
		if info.shared != nil {
			inner = append(slices.Clip(shares), info.shared)
		}

		if info.bind == nil {
			return anyAccepts(info.children, label, inner)
		}

		own := parser{own: info.bind(inner).binder}

		return own.lookup(label) != nil
	})
}

// readClock reads the time once, so that every date in a run is relative to the
// same moment.
func (s *session) readClock() time.Time {
	if s.inv.Now != nil {
		return s.inv.Now()
	}

	return time.Now()
}

// conv is the context for turning text into values.
func (s *session) conv() conv {
	return conv{now: s.now, loc: s.inv.Location}
}
