# Sealeye

A Go library for building command-line tools whose commands are easy to test.

- **Typed input.** Flags and arguments fill a struct. You declare their types, rules, defaults and
  help text in one place.
- **Typed results.** A command returns a value. Sealeye prints it as text or, with `--json`,
  as JSON.
- **Short tests.** Run any command line in memory, with no captured globals and no setup.
- **Built in:** `--help`, `--version`, `--quiet`, `--json`, `--plain`, config files,
  environment variables, prompts, progress bars, shell completion, a manual page,
  exit codes and suggestions for typing mistakes.

> **Status:** early. The API will change before 1.0.

![A survey of four sites: two run at a time, with a bar or a spinner for each](docs/images/survey.gif)

Sealeye needs Go 1.27 or later.

```sh
go get github.com/asphaltbuffet/sealeye
```

## A complete command

A command declares its input, its result and the function that turns one into the other:

<!-- hello -->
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
```

The program itself is one line:

```go
func main() { sealeye.Main(newHello()) }
```

<!-- hello -->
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

`greeting Ada` goes to stderr, which keeps it out of a pipe.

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
