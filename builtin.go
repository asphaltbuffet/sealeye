package sealeye

import (
	"context"
	"embed"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/asphaltbuffet/sealeye/version"
)

// builtinNode marks a command that the library adds to an app.
type builtinNode struct{ CommandOrGroup }

func (n builtinNode) describe() nodeInfo {
	info := n.CommandOrGroup.describe()
	info.builtin = true

	return info
}

// nodes returns the app's commands and then the built-in ones.
func (a *App) nodes() Commands { return a.layout().flat() }

// layout returns the app's commands as declared, sections included, and then the
// built-in ones.
func (a *App) layout() Commands {
	nodes := slices.Clone(a.Commands)

	if name := a.builtins().Completion; name != "" {
		nodes = append(nodes, builtinNode{a.completionCommand(name)})
	}

	if name := a.builtins().Man; name != "" {
		nodes = append(nodes, builtinNode{a.manCommand(name)})
	}

	return nodes
}

func (a *App) manCommand(name string) CommandOrGroup {
	return &Command[None, None]{
		Name:  name,
		Short: "print the manual page",
		Long: "Print the manual page of " + a.Name + " and all its commands.\n\n" +
			"  " + a.Name + " " + name + " > " + a.Name + ".1",
		Examples: []string{name},
		Hidden:   true,
		NoConfig: true,
		Run: func(_ context.Context, streams *IO, _ None) (None, error) {
			return None{}, a.writeMan(streams.Out, version.Get())
		},
	}
}

type completionInput struct{ Shell string }

func (a *App) completionCommand(name string) CommandOrGroup {
	line := a.Name + " " + name

	return &Command[completionInput, None]{
		Name:  name,
		Short: "print a completion script for your shell",
		Long: "Print a script that lets your shell complete " + a.Name + "'s commands, flags and values.\n\n" +
			"bash, in ~/.bashrc:\n" +
			"  eval \"$(" + line + " bash)\"\n\n" +
			"zsh, in ~/.zshrc, after compinit:\n" +
			"  source <(" + line + " zsh)\n\n" +
			"fish:\n" +
			"  " + line + " fish > ~/.config/fish/completions/" + a.Name + ".fish\n\n" +
			"Packages can install the same scripts as files. The one for zsh is called _" + a.Name + ".",
		Examples: []string{name + " bash"},
		// An app with a single command keeps its help short.
		Hidden:   len(a.Commands.flat()) == 0,
		NoConfig: true,
		Input: func(b *Binder, in *completionInput) {
			b.Form(Arg(&in.Shell, "shell", OneOf(shellBash, shellZsh, shellFish)))
		},
		// The script isn't a result, because -qq would hide that.
		Run: func(_ context.Context, streams *IO, in completionInput) (None, error) {
			script, err := completionScript(a.Name, in.Shell)
			if err == nil {
				_, err = io.WriteString(streams.Out, script)
			}

			return None{}, err
		},
	}
}

//go:embed scripts
var scripts embed.FS

// completionScript returns the script that makes shell ask the app what to offer.
func completionScript(app, shell string) (string, error) {
	script, err := scripts.ReadFile("scripts/complete." + shell)
	if err != nil {
		return "", fmt.Errorf("finding the script: %w", err)
	}

	function := strings.Map(func(r rune) rune {
		if strings.ContainsRune(letters+digits, r) {
			return r
		}

		return '_'
	}, app)

	return strings.NewReplacer("NAME", app, "FUNC", function).Replace(string(script)), nil
}

const (
	letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	digits  = "0123456789"
)

// builtinCommands checks the names of the built-in commands, and that the app has
// no commands with those names.
func (c *checker) builtinCommands(a *App) {
	if strings.Trim(a.Name, letters+digits+"._-") != "" || a.Name[0] == '-' {
		c.errs = append(c.errs, fmt.Errorf(
			`app name %q can only have letters, digits, ".", "_" and "-", and not start with "-"`, a.Name))
	}

	names, help := a.builtins(), ""
	if names.Help.Long != "" {
		help = helpCommand
	}

	taken := map[string]bool{}

	for _, name := range []string{help, names.Completion, names.Man} {
		if name != "" && taken[name] {
			c.addf(a.Name, "%q names two built-in commands", name)
		}

		taken[name] = true
	}

	for _, node := range a.Commands.flat() {
		info := node.describe()

		for _, name := range append([]string{info.name}, info.aliases...) {
			switch name {
			case "":
			case help:
				c.addf(a.Name, "%q is a built-in command", name)
			case names.Completion, names.Man:
				c.addf(a.Name, "%q is a built-in command; use App.Builtins to rename or remove it", name)
			}
		}
	}
}
