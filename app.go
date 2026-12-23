package sealeye

import (
	"context"
	"io"
	"reflect"
)

// App is a command-line program.
//
// An App, and every [Group] and [Command] in it, is a definition. Running it
// never changes it, so one App can be run many times and in parallel.
type App struct {
	Name  string
	Short string // one line, shown in help
	Long  string // replaces Short at the top of the app's own help

	// EnvPrefix turns on environment variables for the built-in flags. With the
	// prefix DEMO they are DEMO_QUIET, DEMO_JSON and DEMO_PLAIN.
	EnvPrefix string

	Commands Commands

	// Shared, if set, declares flags for every command that embeds its struct.
	// See [Share].
	Shared *SharedFlags

	// Root, if set, is the command that runs when no subcommand is named.
	Root CommandOrGroup

	// Config describes the app's config file. Nil means there isn't one.
	Config *Config

	// Builtins renames or removes the built-in flags and commands. Nil means [DefaultBuiltins].
	Builtins *Builtins

	// Around, if set, wraps the Run of every command in Commands and Root. Call next
	// to run the command.
	Around func(ctx context.Context, io *IO, next func(context.Context) error) error

	// UI draws progress and colours text on a terminal. Nil means plain text.
	UI UI

	// Help, if set, replaces the layout of help pages. Its output isn't coloured.
	Help func(w io.Writer, data HelpData) error
}

// Commands lists what an [App] or a [Group] offers.
type Commands []CommandOrGroup

// Section lists commands under a heading in help. It changes nothing else: the
// commands keep their names, and routing, hints and completion treat them as if they
// stood in the list of the app or group that holds the section. Sections cannot
// be nested.
func Section(title string, nodes ...CommandOrGroup) CommandOrGroup {
	return &section{title: title, nodes: nodes}
}

type section struct {
	title string
	nodes Commands
}

func (s *section) describe() nodeInfo { return nodeInfo{section: s} }

// flat returns the commands with the contents of sections in their place.
func (c Commands) flat() Commands {
	var all Commands

	for _, node := range c {
		if s := node.describe().section; s != nil {
			all = append(all, s.nodes.flat()...)
		} else {
			all = append(all, node)
		}
	}

	return all
}

// CommandOrGroup is a [Command] or a [Group].
type CommandOrGroup interface {
	describe() nodeInfo
}

// Command is something the user can run. In is its input, a struct that its flags
// and arguments fill. Out is its result, which Run returns and the library prints.
// Out must be a string, [None] or a type with the method
// WriteText(io.Writer) error, which may use [Paint] and [NewTable].
type Command[In, Out any] struct {
	Name    string
	Aliases []string
	Short   string // one line, shown in lists and help
	Long    string // replaces Short at the top of the command's own help

	// Examples are complete command lines without the app's name.
	Examples []string

	Hidden     bool   // leave the command out of help
	Deprecated string // if set, running the command warns with this text
	NoConfig   bool   // never read the config file for this command

	// Input says which flags and arguments fill each field of in. The value a field has
	// when it is declared is its default. Input runs often and must do nothing else.
	Input func(b *Binder, in *In)

	// Validate checks several values together, after each has passed its own
	// rules. It may also change the input.
	Validate func(in *In) error

	// Run does the work. It gets the filled input and returns the result.
	Run func(ctx context.Context, io *IO, in In) (Out, error)
}

// Group is a named set of commands. Running a group on its own shows its help,
// unless Default names a command to run instead.
type Group struct {
	Name       string
	Aliases    []string
	Short      string
	Long       string
	Hidden     bool
	Deprecated string
	Commands   Commands

	// Default, if set, is the name of the command in Commands that runs when the
	// user names none of the group's commands. It takes flags but no arguments.
	Default string

	// Shared, if set, declares flags for every command under the group that
	// embeds its struct. See [Share].
	Shared *SharedFlags
}

// None is the input of a command without flags or arguments, and the result of
// a command that has nothing to report.
type None struct{}

// FlagName names a built-in flag. The zero value removes the flag.
type FlagName struct{ Long, Short string }

// Builtins names the flags that every command accepts, and the commands that every
// app has.
type Builtins struct {
	Help, Version, Quiet, JSON, Plain FlagName

	// NoConfig skips the config file for one run. The flag exists only if the app
	// has a [Config], and the environment variable is EnvPrefix_NO_CONFIG.
	NoConfig FlagName

	// Completion prints a script for a shell, and Man a manual page. An empty
	// name removes the command.
	Completion, Man string
}

// DefaultBuiltins returns the names used when [App.Builtins] is nil.
func DefaultBuiltins() Builtins {
	return Builtins{
		Help:     FlagName{Long: "help", Short: "h"},
		Version:  FlagName{Long: "version"},
		Quiet:    FlagName{Long: "quiet", Short: "q"},
		JSON:     FlagName{Long: "json", Short: "j"},
		Plain:    FlagName{Long: "plain"},
		NoConfig: FlagName{Long: "no-config"},

		Completion: "completion",
		Man:        "man",
	}
}

// nodeInfo is what the rest of the package knows about a command or group.
type nodeInfo struct {
	name, short, long string
	aliases, examples []string
	hidden            bool
	deprecated        string
	noConfig          bool
	builtin           bool                              // added by the library
	section           *section                          // set only for a section; every other field is empty
	children          Commands                          // without sections
	layout            Commands                          // with sections, as declared
	shared            *SharedFlags                      // a group's shared flags, for the commands under it
	defaultName       string                            // a group's default command
	problems          []string                          // mistakes visible without binding
	noResult          bool                              // the result is None
	bind              func(shares []*SharedFlags) *call // nil for a group
}

// call is one use of a command, with its own input value.
type call struct {
	binder   *Binder
	problems []string // embedded structs that the shared flags can't fill
	input    func() any
	validate func() error
	run      func(context.Context, *IO) (any, error)
}

func (g *Group) describe() nodeInfo {
	return nodeInfo{
		name:        g.Name,
		short:       g.Short,
		long:        g.Long,
		aliases:     g.Aliases,
		hidden:      g.Hidden,
		deprecated:  g.Deprecated,
		children:    g.Commands.flat(),
		layout:      g.Commands,
		shared:      g.Shared,
		defaultName: g.Default,
	}
}

func (c *Command[In, Out]) describe() nodeInfo {
	info := nodeInfo{
		name: c.Name, short: c.Short, long: c.Long, aliases: c.Aliases, examples: c.Examples,
		hidden: c.Hidden, deprecated: c.Deprecated, noConfig: c.NoConfig,
		noResult: reflect.TypeFor[Out]() == reflect.TypeFor[None](),
		bind:     c.bind,
	}

	if c.Run == nil {
		info.problems = append(info.problems, "Run is missing")
	}

	if t := reflect.TypeFor[Out](); !info.noResult && !hasText(t) {
		info.problems = append(info.problems, "result type "+t.String()+" has no WriteText method")
	}

	return info
}

// bind makes a new input. The flags of the shares that it embeds come first.
func (c *Command[In, Out]) bind(shares []*SharedFlags) *call {
	in, b := new(In), new(Binder)
	problems := embedShares(b, reflect.ValueOf(in).Elem(), shares)

	if c.Input != nil {
		c.Input(b, in)
	}

	return &call{
		binder:   b,
		problems: problems,
		input:    func() any { return *in },
		validate: func() error {
			if c.Validate == nil {
				return nil
			}

			return c.Validate(in)
		},
		run: func(ctx context.Context, streams *IO) (any, error) { return c.Run(ctx, streams, *in) },
	}
}

type textWriter interface {
	WriteText(w io.Writer) error
}

// hasText reports whether a result of type t can be printed as text.
func hasText(t reflect.Type) bool {
	writer := reflect.TypeFor[textWriter]()

	return t.Kind() == reflect.String || t.Implements(writer) || reflect.PointerTo(t).Implements(writer)
}
