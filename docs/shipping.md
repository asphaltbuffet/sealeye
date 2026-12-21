# Shipping

Every app offers these besides its own commands.

- [Help pages](#help-pages)
- [Shell completion](#shell-completion)
- [Version](#version)
- [Manual page](#manual-page)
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
flags and arguments marked with `.Files()`.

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

## Changing the built-ins

To rename or remove `completion`, `man` or a built-in flag, start from `sealeye.DefaultBuiltins()` and set
`App.Builtins`.
