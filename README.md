# Sealeye

A Go library for building command-line tools whose commands are easy to test.

- **Typed input.** Flags and arguments fill a struct. You declare their types, rules, defaults and
  help text in one place.
- **Typed results.** A command returns a value. Sealeye prints it as text or, with `--json`,
  as JSON.
- **Short tests.** Run any command line in memory, with no captured globals and no setup.
- **Built in:** `--help`, `--version`, `--quiet`, `--json`, `--plain`, `--no-config`, config files,
  environment variables, prompts, progress bars, shell completion, a manual page,
  exit codes and suggestions for typing mistakes.

> **Status:** early. The API will change before 1.0.

![A survey of four sites: two run at a time, with a bar or a spinner for each](docs/images/survey.gif)

Sealeye needs Go 1.27 or later.

```sh
go get github.com/asphaltbuffet/sealeye
```

## A complete command

A command has an input and a result. `Command[greetInput, string]` takes a `greetInput` and returns a string:

<!-- hello -->
```go
// greetInput holds the arguments that greet needs. Each run gets a new one.
type greetInput struct {
	Name  string
	Times int
}

func newGreet() *sealeye.Command[greetInput, string] {
	return &sealeye.Command[greetInput, string]{
		Name:  "greet",
		Short: "greet someone",
		// Input says which argument or flag fills each field.
		Input: func(b *sealeye.Binder, in *greetInput) {
			in.Times = 1 // the default
			b.Form(sealeye.Arg(&in.Name, "name", sealeye.NotEmpty()))
			b.Flag(&in.Times, "times", "n", "how many times", sealeye.Range(1, 10))
		},
		// Run gets the filled input and returns the result. Sealeye prints it.
		Run: greet,
	}
}

func greet(_ context.Context, _ *sealeye.IO, in greetInput) (string, error) {
	return strings.Repeat("Hello, "+in.Name+"!\n", in.Times), nil
}

func newHello() *sealeye.App {
	return &sealeye.App{
		Name:     "hello",
		Short:    "a friendly program",
		Commands: sealeye.Commands{newGreet()},
	}
}
```

The program itself is one line:

```go
func main() { sealeye.Main(newHello()) }
```

<!-- hello -->
```console
$ hello greet Ada --times 2
Hello, Ada!
Hello, Ada!

$ hello greet Ada --times 99
hello greet: --times 99 must be between 1 and 10
Usage: hello greet <name> [flags]
Run 'hello greet --help' for more.
```

If you know Cobra, [Coming from Cobra](docs/cobra.md) shows this command in both libraries.

## When to return a struct

Every command with a result accepts `--json`. A string gives a script only one piece of text:

<!-- hello -->
```console
$ hello greet Ada --times 2 --json
"Hello, Ada!\nHello, Ada!\n"
```

When a script needs the parts, return a struct. `WriteText` says how it looks as text:

<!-- hello struct -->
```go
type greeting struct {
	Lines []string `json:"lines"`
}

// WriteText prints the result when the user doesn't ask for JSON.
func (g greeting) WriteText(w io.Writer) error {
	_, err := fmt.Fprintln(w, strings.Join(g.Lines, "\n"))

	return err
}

func greetLines(_ context.Context, _ *sealeye.IO, in greetInput) (greeting, error) {
	return greeting{Lines: slices.Repeat([]string{"Hello, " + in.Name + "!"}, in.Times)}, nil
}
```

The command becomes a `Command[greetInput, greeting]` with `Run: greetLines`. Its text stays the same, and `--json`
now prints the parts:

<!-- hello struct -->
```console
$ hello greet Ada --times 2
Hello, Ada!
Hello, Ada!

$ hello greet Ada --times 2 --json
{
  "lines": [
    "Hello, Ada!",
    "Hello, Ada!"
  ]
}
```

## Testing it

```go
// Every command: clashing names, missing help text, examples that don't parse.
func TestCLI(t *testing.T) { sealeyetest.Check(t, newHello) }

// A whole run, in memory.
func TestGreet(t *testing.T) {
	got := sealeyetest.Run(t, newHello(), "greet Ada")
	if got.Code != 0 || got.Stdout != "Hello, Ada!\n" {
		t.Errorf("got %+v", got)
	}
}
```

## Learn more

| Guide | What it covers |
|---|---|
| [Coming from Cobra](docs/cobra.md) | the same command in both libraries, and what moved where |
| [Input](docs/input.md) | flags, arguments, rules, environment variables, config files |
| [Output](docs/output.md) | text and JSON results, colour, tables, errors, exit codes |
| [Progress](docs/progress.md) | spinners, bars, and tasks that run in parallel |
| [Prompts](docs/prompts.md) | questions, confirmations, secrets |
| [Testing](docs/testing.md) | the `sealeyetest` package |
| [Shipping](docs/shipping.md) | help pages, shell completion, the version, a manual page |

The [API reference](https://pkg.go.dev/github.com/asphaltbuffet/sealeye) is on pkg.go.dev.

## Try it

[`examples/harbor`](examples/harbor/README.md) is a make-believe program that uses most of the library. Its
data is invented. It changes nothing, so try anything. From a clone of this repository, run:

```sh
go run ./examples/harbor survey
go run ./examples/harbor charts fetch --speed 0.5
go run ./examples/harbor log grey 80
```

## Development

The tools come from a Nix dev shell. Run `direnv allow` or `nix develop`, then:

```sh
just dev   # lint and test
just fmt   # format
just gifs  # record docs/images again
just       # list the other recipes
```

## Licence

[MIT](LICENSE)
