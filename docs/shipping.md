# Shipping

Every app offers these besides its own commands.

- [Help pages](#help-pages)
- [Shell completion](#shell-completion)
- [Version](#version)
- [Manual page](#manual-page)
- [Reference documentation](#reference-documentation)
- [Changing the built-ins](#changing-the-built-ins)

## Help pages

Sealeye builds help from the same declarations as the input, so choices and defaults match what the command accepts:

![The help page of harbor log, with its arguments, flags and defaults](images/help.gif)

`Short` is the line shown in lists. `Long` replaces it at the top of the command's own page. Each of the
`Examples` is a command line without the app's name. If one doesn't parse, `sealeyetest.Check` fails.

To replace the layout, set `App.Help`.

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
	Placeholder("DATE").
	Suggest(func(context.Context, *sealeye.IO) ([]sealeye.Suggestion, error) { return daysAt(in.Sites), nil })
```

`in` holds what is on the line so far. After `--site sandbar`, Tab offers only the days with a sighting there.
Each `sealeye.Suggestion` has a `Value` and an optional `Help`. Zsh and fish show `Help` beside the value, and bash offers the value alone.

![Pressing Tab after harbor list --date offers the days with a sighting count, then fewer after --site sandbar](images/complete.gif)

Tab opens the config file only if a `Suggest` function asks for it with `io.Source()`. It offers file names only for
flags and arguments marked with `.Files()`, and for those of type `sealeye.Path` or `sealeye.File`.

`sealeyetest.Complete` [tests what Tab offers](testing.md#completion).

## Version

`--version` uses the build information that Go embeds. To set it yourself:

```sh
go build -ldflags "-X github.com/asphaltbuffet/sealeye/version.Version=1.2.3"
```

Set `Commit` and `Date` the same way.

## Manual page

The `man` command prints one page about the program and all its commands. Help leaves it out, because it
is for whoever packages the program:

```sh
harbor man > harbor.1
```

## Reference documentation

The `sealeyedoc` package writes documentation from the same data as help. Apps that don't import it don't link it, and the app gets no new command. Run it from `go generate`:

```go
//go:generate go run ./internal/gendocs
```

```go
func main() {
	app := cli.New() // the same App that main runs
	must(sealeyedoc.Markdown(app).Write("docs/reference"))
}
```

| Function | Output |
|---|---|
| `Markdown(app)` | one `.md` page for each command and group, such as `harbor_log.md`, linked to each other |
| `ReST(app)` | the same as `.rst` pages, linked with the `:doc:` role of Sphinx |
| `YAML(app)`, `JSON(app)` | one document that describes the whole app |

`Markdown` and `ReST` return `sealeyedoc.Files`, and its `Write(dir)` makes the directory and the files. It replaces files with the same names and leaves the others, so pages of a command that you removed or hid stay: empty the directory first, if the generator owns it. A page is named after the command's path with each character other than a letter, digit, `-` or `.` replaced by `_`, so `demo a_b` and `demo a b` would share a name; avoid such names. Every page covers the command's sections, its flags with their defaults, choices and environment variables, the flags it inherits from the app and its groups, and the rules between flags. Hidden commands and flags are left out. The same app always gives the same files, with no dates or version numbers. Text from the app is escaped, so a `*` or `|` in a help text shows as it is.

YAML and JSON use the same field names. `sealeyedoc.Describe(app)` returns the data they encode, and the tags of `sealeyedoc.Document` name the fields:

| Field | Holds |
|---|---|
| `name`, `commands` | the app's name, and one entry for the app itself and each command and group |
| `path`, `short`, `long`, `usage` | what the help page says; `usage` is a list of lines |
| `deprecated`, `aliases`, `examples` | as in help; examples include the app's name |
| `commands`, `sections` | the commands on the page that are outside any section, and the sections, each with a `title` and its `commands` |
| `arguments`, `flags`, `global_flags` | entries with `name`, `short_name`, `type`, `help`, `default`, `required`, `choices`, `env`, `negatable`, `aliases` and `deprecated` |
| `exclusive`, `together`, `at_least_one` | sets of flag names that are rules between flags |

Fields that are empty are left out.

[`examples/harbor/docs/reference`](../examples/harbor/docs/reference) holds all four for harbor. Its test fails when they are out of date, and `go generate ./examples/harbor` rewrites them. Harbor's definition is in package `main`, which no program can import, so its test does the writing.

## Changing the built-ins

To rename or remove `completion`, `man` or a built-in flag, start from `sealeye.DefaultBuiltins()` and set
`App.Builtins`.
