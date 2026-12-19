# Sealeye

A Go library for building command-line tools whose commands are easy to test.

- **Typed input.** Flags and arguments fill a struct. Their types, rules, defaults and help
  text are declared in one place.
- **Typed results.** A command returns a value. Sealeye prints it as text or, with `--json`,
  as JSON.
- **Short tests.** Run any command line in memory, with no captured globals and no setup.
- **Built in:** `--help`, `--version`, `--quiet`, `--json`, `--plain`, config files,
  environment variables, prompts, progress bars, shell completion, a manual page,
  suggestions for typing mistakes and sensible exit codes.

> **Status:** early. The API will change before 1.0.

![A survey of four sites: two run at a time, with a bar or a spinner for each](docs/images/survey.gif)

Needs Go 1.27 or later.

```sh
go get github.com/asphaltbuffet/sealeye
```

## A complete command

```go
type greetInput struct {
	Name  string
	Times int
}

type greeting struct {
	Lines []string `json:"lines"`
}

func (g greeting) WriteText(w io.Writer) error {
	for _, line := range g.Lines {
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}

	return nil
}

func newGreet() *sealeye.Command[greetInput, greeting] {
	return &sealeye.Command[greetInput, greeting]{
		Name:     "greet",
		Short:    "greet someone",
		Examples: []string{"greet Ada --times 2"},
		Input: func(b *sealeye.Binder, in *greetInput) {
			in.Times = 1
			b.Form(sealeye.Arg(&in.Name, "name", sealeye.NotEmpty()))
			b.Flag(&in.Times, "times", "n", "how many times", sealeye.Range(1, 10)).Env("HELLO_TIMES")
		},
		Run: greet,
	}
}

func greet(_ context.Context, io *sealeye.IO, in greetInput) (greeting, error) {
	io.Status("greeting %s", in.Name)

	var g greeting
	for range in.Times {
		g.Lines = append(g.Lines, "Hello, "+in.Name+"!")
	}

	return g, nil
}

func newHello() *sealeye.App {
	return &sealeye.App{
		Name:      "hello",
		Short:     "a friendly program",
		EnvPrefix: "HELLO",
		Commands:  []sealeye.Node{newGreet()},
	}
}

func main() { sealeye.Main(newHello()) }
```

```console
$ hello greet Ada --times 2
greeting Ada
Hello, Ada!
Hello, Ada!

$ hello greet Ada --times 99
hello greet: --times 99 must be between 1 and 10
Usage: hello greet <name> [flags]
Run 'hello greet --help' for more.
```

`greeting Ada` goes to stderr, so it never ends up in a pipe.

## Testing it

```go
// Every command: clashing names, missing help text, examples that don't parse.
func TestCLI(t *testing.T) { sealeyetest.Check(t, newHello) }

// What a command line means, without running the command.
func TestTimesFromEnvironment(t *testing.T) {
	in, err := sealeyetest.Parse[greetInput](t, newHello(), "greet Ada", sealeyetest.Env("HELLO_TIMES", "3"))
	if err != nil || in.Times != 3 {
		t.Errorf("got %+v, %v", in, err)
	}
}

// A whole run.
func TestGreet(t *testing.T) {
	got := sealeyetest.Run(t, newHello(), "greet Ada")
	if got.Code != 0 || got.Stdout != "Hello, Ada!\n" {
		t.Errorf("got %+v", got)
	}
}
```

Tests can run in parallel. They start with an empty environment, no config and no terminal;
options such as `Env`, `Config`, `Stdin` and `Answer` add what a test needs. A handler is an
ordinary function, and `sealeyetest.IO` gives it an `IO` when you want to call it directly.

## A bigger example

[`examples/harbor`](examples/harbor) is a make-believe program that uses most of the library. Its
data is invented and it changes nothing, so try anything:

```sh
go run ./examples/harbor survey
go run ./examples/harbor charts fetch --speed 0.5
go run ./examples/harbor log grey 80
```

<!-- harbor -->
```console
$ harbor list --species grey
DATE        SITE        SPECIES  COUNT
2026-05-02  north-pier  grey     14
2026-05-03  kelp-point  grey     31

$ harbor log walrus 900
harbor log: <species> "walrus" must be one of: grey, harbor, ringed
harbor log: <count> 900 must be between 1 and 500
Usage: harbor log <species> <count> [flags]
Run 'harbor log --help' for more.
```

The rest of this page quotes it. Its tests show how to test progress, prompts and config files.

## Where a value comes from

The command line, then the environment, then the config file, then the default. Environment
variables and config keys apply only where a flag names them with `Env` or `Config`. An empty
environment variable counts as unset.

The `viperconfig` package reads config files with [Viper](https://github.com/spf13/viper):

```go
Config: viperconfig.New("config-file", "c", loadConfig),
```

<!-- harbor: main.go -->
```go
func loadConfig(v *viper.Viper, path string, getenv func(string) (string, bool)) error {
	if path != "" {
		v.SetConfigFile(path)

		return v.ReadInConfig()
	}

	home, ok := getenv("HOME")
	if !ok {
		return nil
	}

	v.SetConfigFile(filepath.Join(home, ".harbor.toml"))

	if err := v.ReadInConfig(); !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}
```

`viperconfig.From(io)` gives a handler the `*viper.Viper` for settings that aren't flags. If your app
has its own config type, `viperconfig.Wrap` and `Unwrap` carry that instead.

Programs that don't import it don't link Viper.

## Rules for values

`Min`, `Max`, `Range`, `OneOf`, `NotEmpty` and your own `Check(func(T) error)` go last when you declare a flag
or argument. `Each(...)` applies rules to every value of a repeated flag, and
`IfSet(...)` to an optional one held in a pointer. These are some of the flags of `harbor list`:

<!-- harbor: list.go -->
```go
in.Min = 1
b.Flag(&in.Species, "species", "s", "only this species", sealeye.OneOf(allSpecies()...)).
	Env("HARBOR_SPECIES").
	Config("list.species")
b.Flag(&in.Sites, "site", "", "only this site; can be repeated", sealeye.Each(sealeye.OneOf(allSites()...)))
b.Flag(&in.Min, "min", "m", "only sightings of at least this many seals", sealeye.Min(1))
```

## Shell completion

Every app has a `completion` command, which prints a script for bash, zsh or fish:

```sh
source <(harbor completion zsh)
```

`harbor completion --help` says where to put that. Tab then offers commands, flags and the values
of `OneOf`. For values that are only known at run time, add `Suggest`:

<!-- harbor: list.go -->
```go
b.Flag(&in.Date, "date", "", "only this day").
	Suggest(func(context.Context, *sealeye.IO) ([]string, error) { return daysAt(in.Sites), nil })
```

`in` holds what is on the line so far, so after `--site sandbar` only the days with a sighting there are
offered. Pressing Tab never opens the config file, unless a `Suggest` function asks for it with `io.Source()`.
File names are offered only for flags and arguments marked with `.Files()`.

In a test, `sealeyetest.Complete` presses Tab:

```go
got := sealeyetest.Complete(t, newHarbor(), "list --site sandbar --date ")
// got.Values is 2026-05-02 and 2026-05-03
```

## Progress

`Do` shows that something is going on. It is a spinner until the task knows its total, and
then a bar:

<!-- harbor: charts.go -->
```go
err := io.Do(ctx, "Fetching charts", func(ctx context.Context, task *sealeye.Task) error {
	// A spinner, until it's known how many charts there are.
	task.Detail("asking for the list")

	if err := pause(ctx, findCharts, in.Speed); err != nil {
		return err
	}

	// Now a bar.
	task.Detail("")
	task.Total(chartCount)

	for chart := 1; chart <= chartCount; chart++ {
		if err := pause(ctx, fetchOneTime, in.Speed); err != nil {
			return err
		}

		task.Add(1)

		if chart == oldChart {
			io.Warn("chart %d is out of date", chart)
		}
	}

	return nil
})
```

![A spinner that becomes a progress bar, with a warning above it](docs/images/charts.gif)

To follow a copy, give the task to `io.TeeReader`.

`Tasks` shows several rows, which may run in parallel:

<!-- harbor: survey.go -->
```go
err := io.Tasks(ctx, func(ctx context.Context, list *sealeye.TaskList) error {
	tasks := make([]*sealeye.Task, len(todo))
	for i, c := range todo {
		tasks[i] = list.Add(c.site)
	}

	var wg sync.WaitGroup

	boats := make(chan struct{}, in.Boats)

	for i, c := range todo {
		boats <- struct{}{} // wait until a boat is free

		if ctx.Err() != nil {
			break
		}

		tasks[i].Start()
		wg.Go(func() {
			result.Sites[i] = visit(ctx, tasks[i], c, in.Speed)
			<-boats
		})
	}

	wg.Wait()

	return ctx.Err()
})
```

In a pipe, or with `--plain`, the same survey prints lines:

<!-- harbor -->
```console
$ harbor survey
north-pier
sandbar
north-pier: done (14 seals)
kelp-point
sandbar: done (25 seals)
fog-rock
fog-rock: failed (too foggy to count)
kelp-point: done (31 seals)
✓ north-pier  14 seals
✓ sandbar     25 seals
✓ kelp-point  31 seals
✗ fog-rock    too foggy to count
harbor: 1 of 4 sites failed
```

Animation and colour need a `UI`. `charmui` is one, styled with
[Lip Gloss](https://github.com/charmbracelet/lipgloss) in your terminal's own 16 colours:

```go
app := &sealeye.App{Name: "hello", UI: charmui.New()}
```

Without a `UI`, and with `--plain`, in a pipe, in a test or on a `TERM=dumb` terminal, each
task prints a line when it starts and one when it ends. The display disappears when the work
is done. Meanwhile, print through `io`: whole lines appear above the display and prompts
pause it, but anything written to `os.Stderr` directly will garble it. A child
process that is given `io.Err` writes to a pipe, so it may show less than on a terminal. `NO_COLOR` turns off
colour, also in help and messages.

## Colour in results

`Paint` gives a result's text the look of the app's `UI`, and `NewTable` lines up its columns:

![A table of sightings, with a bold header and coloured site names](docs/images/list.gif)

<!-- harbor: survey.go -->
```go
func (r surveyResult) WriteText(w io.Writer) error {
	paint := sealeye.Paint(w)
	table := sealeye.NewTable(w)

	for _, s := range r.Sites {
		role, mark, text := sealeye.RoleGood, "✓", fmt.Sprintf("%d seals", s.Seals)
		if s.Error != "" {
			role, mark, text = sealeye.RoleError, "✗", s.Error
		}

		table.Row(paint(role, mark)+" "+s.Site, paint(role, text))
	}

	return table.Flush()
}
```

The roles are `RoleHeading`, `RoleName`, `RoleMuted`, `RoleWarning`, `RoleError` and `RoleGood`. The text
stays plain wherever colour isn't allowed, so there is nothing to check. Pass both functions the `w` that
`WriteText` received: they can't see through a writer that wraps it, and then the text is plain.

`ColorAllowed(w)` is for a result that does its own styling, with Lip Gloss for example. In a test,
`sealeyetest.Marked()` shows styles as marks, such as `«good:14 seals»`.

## Exit codes

| Case | Printed to stderr | Code |
|---|---|---|
| Success | nothing | 0 |
| The command returns an error | the message | 1 |
| Wrong flags or arguments, or `sealeye.Usagef(...)` | the problems and a usage line | 2 |
| `sealeye.WithCode(n, err)` | the message | n |
| `sealeye.KeepResult(err)` | the message; the result is printed too | 1, or the code in `err` |
| `sealeye.Exit(n)` | nothing; the result is still printed | n |
| Ctrl+C | nothing | 130 |

`KeepResult` is how the survey above printed its counts as well as an error:

<!-- harbor: survey.go -->
```go
// The other counts are still good, so print them too.
return result, sealeye.KeepResult(fmt.Errorf("%d of %d sites failed", failed, len(todo)))
```

## Quiet and JSON

| Output | normal | `-q` | `-qq` |
|---|---|---|---|
| Progress and status | shown | hidden | hidden |
| Warnings | shown | shown | hidden |
| Result as text | shown | shown | hidden |
| Result with `--json` | shown | shown | shown |
| Errors | shown | shown | shown |

`--json` also hides progress and status lines, and prints errors as a JSON object on stderr. With
`EnvPrefix: "HELLO"`, the variables `HELLO_QUIET`, `HELLO_JSON` and `HELLO_PLAIN` work too.

## Version

`--version` uses the build information that Go embeds. To set it yourself:

```sh
go build -ldflags "-X github.com/asphaltbuffet/sealeye/version.Version=1.2.3"
```

`Commit` and `Date` can be set the same way.

## Manual page

The `man` command prints one page about the program and all its commands. It isn't listed in help, because it
is meant for whoever packages the program:

```sh
harbor man > harbor.1
```

To rename or remove `completion`, `man` or a built-in flag, start from `sealeye.DefaultBuiltins()` and set
`App.Builtins`.

## Development

The tools come from a Nix dev shell. Use `direnv allow`, or `nix develop`, then:

```sh
just dev   # lint and test
just fmt   # format
just gifs  # record docs/images again
just       # list the other recipes
```

## Licence

[MIT](LICENSE)
