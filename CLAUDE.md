# CLAUDE.md

## Agent skills

### Issue tracker

Issues and specs live in GitHub Issues at `asphaltbuffet/sealeye`, managed with `gh`. See `docs/agents/issue-tracker.md`.

### Triage labels

The five default labels: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.

## Development

All tools come from the dev shell in `flake.nix`. Enter it with `direnv` or `nix develop`, or
prefix a command: `nix develop --command just dev`. `just` only runs tasks, and `flake.lock` is the
only place that pins tools: don't name a tool's version anywhere else.

- `just dev`: lint, then test with the race detector
- `just fmt`: format Go, Nix and the justfile
- `just`: list the other recipes
- `go test . -run Help -update`: accept changed help pages in `testdata/help`
- `go test ./examples/harbor -run Help -update`: the same for the example
- `go test . -run ManPage -update`: accept a changed manual page in `testdata/man`
- `just gifs`: record the `docs/images` that a change to how things look has made out of date; `FORCE=1 just gifs` records all

`README.md` is the short introduction, and the detail belongs in the guides, `docs/*.md`. Both quote
`examples/harbor`, and a test there compares them: code after `<!-- harbor: FILE.go -->`,
output after `<!-- harbor -->`. After `<!-- hello -->` or `<!-- hello struct -->`, the README and `docs/cobra.md` quote
`example_test.go`. Another test checks the
links. Judge and document looks with harbor.

### Releases

- `changie new`: describe a change that users would notice, in the same pull request
- `just pre-release <major|minor|patch>`: collect the fragments; open a pull request with the result.
  At v0.x, breaking changes are `minor` and the rest are `patch`.
- `just release`: tag and publish. Only the owner runs it, since a published version is final.

## Rules for the code

- No dependency on Cobra, pflag, Kong or Fang. In the library, only `viperconfig` may
  import Viper, and only `charmui` may import Charm packages. The example may use Viper.
- Only `main.go` may use the process's arguments, environment, streams, signals or exit. A
  test enforces this.
- A run never writes to an `App`, `Group` or `Command`. Run state lives in `session`.
- No package-level variables that change, except in `version`.
- stdout carries a command's result and nothing else.
- Everything written to the terminal goes through `display`, which holds one lock. Never
  write to `IO.Out` or `IO.Err` while holding it.
- Write the failing test first. Tests use the standard `testing` package and run in parallel.

## Where things are

| File | Holds |
|---|---|
| `app.go`, `binder.go`, `check.go` | definitions, declaring inputs, checking definitions |
| `shared.go` | flags that an app or group shares with the commands under it |
| `rules.go`, `value.go` | validation rules, turning text into typed values |
| `route.go`, `parse.go` | one run's state and finding the command; reading flags |
| `source.go`, `resolve.go` | environment and config; filling and validating the input |
| `invoke.go`, `output.go`, `errors.go` | running a command, printing results and errors |
| `help.go`, `suggest.go` | help pages, "did you mean" |
| `complete.go`, `shells.go`, `scripts/` | what could come next on a line; answering bash, zsh and fish |
| `builtin.go`, `man.go` | the `completion` and `man` commands, the manual page |
| `text.go` | styles, tables and warnings in results |
| `io.go`, `prompt.go`, `main.go` | what handlers get, prompts, the real process |
| `ui.go`, `progress.go`, `display.go` | how things look, tasks, drawing on the terminal |
| `version/`, `sealeyetest/` | build version, test helpers |
| `sealeyedoc/` | Markdown, ReST, YAML and JSON reference documentation, for `go generate` |
| `viperconfig/`, `charmui/` | Viper, the Charm look |
| `examples/harbor/`, `docs/tapes/` | the example program, and recordings of it |
| `justfile`, `tools/`, `.changes/` | tasks, the longer ones as scripts; release notes |
