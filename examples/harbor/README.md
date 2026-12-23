# harbor

An example of a program built with [Sealeye](../../README.md). It pretends to watch seals: its data is invented, and
it changes nothing on your computer.

Run it from the root of the repository:

```sh
go run ./examples/harbor --help
```

| Try | It shows | Code | Guide |
|---|---|---|---|
| `harbor list --species grey` | rules, environment, config, tables, completion of dates, date and relative-date flags | [`list.go`](list.go) | [Input](../../docs/input.md), [Output](../../docs/output.md) |
| `harbor survey` | tasks in parallel, partial failure | [`survey.go`](survey.go) | [Progress](../../docs/progress.md) |
| `harbor charts fetch` | a group with a default command, and a spinner that becomes a bar | [`charts.go`](charts.go) | [Progress](../../docs/progress.md) |
| `harbor log grey 80` | arguments, a confirmation | [`log.go`](log.go) | [Prompts](../../docs/prompts.md) |
| `harbor share --webhook URL --user ann` | aliases, renamed and deprecated flags, flags that go together, at least one of several | [`share.go`](share.go) | [Input](../../docs/input.md) |
| `harbor scope sandbar -- --zoom 8` | the arguments after `--`, kept for another program | [`scope.go`](scope.go) | [Input](../../docs/input.md) |
| `harbor login` | a secret | [`login.go`](login.go) | [Prompts](../../docs/prompts.md) |

Add `--json`, `--plain` or `-q` to see how the output changes. `--speed 0.5` slows `survey` and `charts fetch` down
to half speed.

[`main.go`](main.go) puts the app together and loads `~/.harbor.toml`. Each command has tests next to it, and
[`pages_test.go`](pages_test.go) checks the help pages.
