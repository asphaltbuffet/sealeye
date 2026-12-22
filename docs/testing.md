# Testing

The `sealeyetest` package runs command lines in memory. Each test starts with an empty environment,
no config and no terminal, so tests can run in parallel.

- [Four kinds of test](#four-kinds-of-test)
- [Setting up a run](#setting-up-a-run)
- [Prompts](#prompts)
- [Completion](#completion)

## Four kinds of test

These test the `greet` command from the [README](../README.md#a-complete-command).

```go
// Every command: clashing names, missing help text, examples that don't parse.
func TestCLI(t *testing.T) { sealeyetest.Check(t, newHello) }

// What a command line means, without running the command.
func TestTimes(t *testing.T) {
	in, err := sealeyetest.Parse[greetInput](t, newHello(), "greet Ada --times 3")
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

// The handler on its own. It is an ordinary function.
func TestGreetTwice(t *testing.T) {
	io, _ := sealeyetest.IO(t)

	got, err := greet(t.Context(), io, greetInput{Name: "Ada", Times: 2})
	if err != nil || got != "Hello, Ada!\nHello, Ada!\n" {
		t.Errorf("got %q, %v", got, err)
	}
}
```

Give every app the first one. It also checks the help pages, completion scripts and manual page. It never runs a
command.

`Run` also returns the command's result as `Value`, so a test can compare that instead of text.

## Setting up a run

Options add what a test needs:

| Option | What it does |
|---|---|
| `Env(name, value)` | sets an environment variable |
| `Config(key, values...)` | sets a config key, without a file |
| `UseConfig()` | opens the app's real config file |
| `Stdin(text)` | supplies standard input |
| `Answer(question, answer)` | answers a prompt |
| `Terminal()` | makes the streams look like a terminal |
| `Marked()` | shows styles as marks, such as `«good:14 seals»` |
| `Now(time)` | fixes the current time, for dates such as `yesterday` |
| `Location(zone)` | fixes what local time means, so dates read the same on every machine |

`sealeyetest` splits a command line at spaces. Quotes keep text together. To keep a path one argument, wrap it in
`sealeyetest.Quote`.

## Prompts

`Answer` takes the text of the question. For `Confirm`, the answer is `yes` or `no`. For `Choose`, it is a number
or a name. Anything else makes the command return an error instead of asking again, so check the result
of `Run`:

```go
got := sealeyetest.Run(t, newHarbor(), "log grey 80", sealeyetest.Answer("Log 80 seals?", "yes"))
```

Once a test gives one answer, a question without an answer fails it. An unused answer fails it too.

## Completion

`Complete` presses Tab at the end of the line:

```go
got := sealeyetest.Complete(t, newHarbor(), "list --site sandbar --date ")
// got.Values is 2026-05-02 and 2026-05-03
```

For tests of progress and config files, see [`examples/harbor`](../examples/harbor).

Next: [Shipping](shipping.md)
