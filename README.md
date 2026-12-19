# Sealeye

A Go library for building command-line tools whose commands are easy to test.

- **Typed input.** Flags and arguments fill a struct. Their types, rules, defaults and help
  text are declared in one place.
- **Typed results.** A command returns a value. Sealeye prints it as text or, with `--json`,
  as JSON.
- **Short tests.** Run any command line in memory, with no captured globals and no setup.
- **Built in:** `--help`, `--version`, `--quiet`, `--json`, `--plain`, config files,
  environment variables, prompts, progress bars, suggestions for typing mistakes and
  sensible exit codes.

> **Status:** early. The API will change before 1.0. Shell completion and man pages aren't
> written yet.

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

## Where a value comes from

The command line, then the environment, then the config file, then the default. Environment
variables and config keys apply only where a flag names them with `Env` or `Config`. An empty
environment variable counts as unset.

The `viperconfig` package reads config files with [Viper](https://github.com/spf13/viper):

```go
Config: viperconfig.New("config-file", "c", func(v *viper.Viper, path string, getenv func(string) (string, bool)) error {
	if path == "" {
		home, _ := getenv("HOME")
		path = filepath.Join(home, ".hello.toml")
	}
	v.SetConfigFile(path)
	return v.ReadInConfig()
}),
```

`viperconfig.From(io)` gives a handler the `*viper.Viper` for settings that aren't flags. If your app
has its own config type, `viperconfig.Wrap` and `Unwrap` carry that instead.

Programs that don't import it don't link Viper.

## Rules for values

`Min`, `Max`, `Range`, `OneOf`, `NotEmpty` and your own `Check(func(T) error)` go last when you declare a flag
or argument. `Each(...)` applies rules to every value of a repeated flag, and
`IfSet(...)` to an optional one held in a pointer:

```go
b.Flag(&in.Tags, "tag", "t", "labels", sealeye.Each(sealeye.NotEmpty()))
b.Flag(&in.Timeout, "timeout", "", "time limit", sealeye.IfSet(sealeye.Min(time.Second)))
```

## Progress

`Do` shows that something is going on. It is a spinner until the task knows its total, and
then a bar. A task is also a writer, so it can follow a copy:

```go
err := io.Do(ctx, "Downloading", func(ctx context.Context, task *sealeye.Task) error {
	task.Total(resp.ContentLength)
	_, err := fileio.Copy(file, fileio.TeeReader(resp.Body, task))
	return err
})
```

(`fileio` is the standard `io` package, renamed because the handler's `io` hides it.)

`Tasks` shows several rows, which may run in parallel:

```go
err := io.Tasks(ctx, func(ctx context.Context, list *sealeye.TaskList) error {
	one, two := list.Add("Part 1"), list.Add("Part 2")
	one.Start()
	one.Done("280")
	two.Start()
	two.Fail("got 9, expected 8")
	return nil
})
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

## Development

The tools come from a Nix dev shell. Use `direnv allow`, or `nix develop`, then:

```sh
mise run dev   # lint and test
mise run fmt   # format
```

## Licence

[MIT](LICENSE)
