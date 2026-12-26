# Input

A command's `Input` function says which flags and arguments fill the fields of a struct, the input. Sealeye converts
and checks the values, then passes the filled struct to `Run`. Each run gets a new one.

- [Flags and arguments](#flags-and-arguments)
- [Flags that commands share](#flags-that-commands-share)
- [Rules for values](#rules-for-values)
- [Where a value comes from](#where-a-value-comes-from)
- [Config files](#config-files)

## Flags and arguments

This is the input of `harbor log <species> <count>`:

<!-- harbor: log.go -->
```go
in.Site = "north-pier"
b.Form(
	sealeye.Arg(&in.Species, "species", sealeye.OneOf(allSpecies()...)).Help("what you saw"),
	sealeye.Arg(&in.Count, "count", sealeye.Range(1, mostSeals)).Help("how many you saw"),
)
b.Flag(&in.Site, "site", "", "where you saw them", sealeye.OneOf(allSites()...))
b.Flag(&in.Yes, "yes", "y", "don't ask about large counts")
```

The type of a field decides what a flag or argument accepts: a string, boolean, number, `time.Duration`, `time.Time` (see [Durations and dates](#durations-and-dates)), `sealeye.Bytes` (see [Sizes](#sizes)), `sealeye.Path` or `sealeye.File` (see [Paths and files](#paths-and-files)), or a type
with an `UnmarshalText` method. The value that a field already has is its default, like `in.Site` here.

| To get | Use |
|---|---|
| A flag that can be repeated | a slice field |
| A flag that fills a map, as in `--label env=prod` | a `map[string]T` field, see [Maps](#maps) |
| A flag that may be absent, which differs from zero | a pointer field |
| A flag that counts its uses, such as `-vvv` | `b.Count` |
| A boolean that `--no-name` turns off, shown as `--[no-]name` | `.Negatable()` |
| A name for the flag's value in help, such as `--date DATE` | `.Placeholder("DATE")` |
| A flag that must be set | `.Required()` |
| A second name for a flag, shown in help | `.Alias("colour")` |
| A flag that still works but warns | `.Deprecated("use --format")` |
| A flag that was renamed; the old name works, warns and stays out of help | `.Renamed("old")` |
| Flags that can't be used together | `b.Exclusive("one", "other")` |
| Flags that must be set all together or not at all | `b.Together("user", "password")` |
| Flags of which at least one must be set | `b.AtLeastOne("file", "url")` |
| An argument that may be left out | `.Optional()` |
| An argument that takes one or more values | `sealeye.Args`, which comes last |
| A command that accepts different numbers of arguments | one `b.Form` for each number |

A negatable flag takes both forms. The last one on the line wins. Harbor's `list` prints column names unless you
give it `--no-header`:

<!-- harbor: list.go -->
```go
in.Header = true
b.Flag(&in.Header, "header", "", "print the column names").Negatable()
```

Help shows it as `--[no-]header`. The negative form takes no value, so `--no-header=false` is a usage error.
`App.Check` rejects `.Negatable()` on a flag that isn't boolean, and a declared `--no-header` beside a negatable
`--header`.

Help names a flag's value after its type, as in `--host string`. `.Placeholder("DATE")` replaces that name, in help and in
the manual page. `App.Check` rejects a placeholder on a boolean or counting flag, which takes no value.

### Arguments for another program

A command that starts another program needs to know which arguments are the program's. `b.AfterDashes` keeps everything after `--` in a `[]string` field, unread and in order:

```go
b.Form(sealeye.Arg(&in.Site, "site"))
b.AfterDashes(&in.ScopeArgs, "scope args")
```

With it, `harbor scope sandbar -- --zoom 8` fills `Site` with `sandbar` and `ScopeArgs` with `[--zoom 8]`. Built-in flags such as `--help` after `--` are passed on too. These arguments do not count when shapes are matched, and the usage line ends in `[-- <scope args>...]`. On such a command, an unknown flag before `--` is still an error, now with the hint "to pass it on, put it after --"; a mistyped flag is never ignored. Completion offers nothing after `--`. A command that doesn't declare it treats `--` as before: what follows is ordinary arguments.

`Input` runs often, also for help and completion. It must do nothing but declare.

## Durations and dates

A `time.Duration` takes the units of Go (`90s`, `1h30m`) and also days and weeks: `2w1d`, `1d12h`. A day is always 24
hours and a week 7 days. Months and years aren't units, because their length varies. Help and messages print a
duration the same way, without zero parts: a default of two weeks shows as `2w`.

A `time.Time` takes these, in local time:

| Text | Meaning |
|---|---|
| `2026-12-20` | the start of that day |
| `2026-12-20 15:04` | that minute |
| `2026-12-20T15:04:05Z` | RFC 3339, with its own zone |

Help shows the type as `date`. A default prints in the shortest of these forms that reads back to the same moment.

On the command line only, a date may also be relative. Text in any case works, and a hyphen can replace a space, so
`last-friday` needs no quotes.

| Text | Meaning |
|---|---|
| `today`, `yesterday`, `tomorrow` | the start of that day |
| `last friday` | the start of the latest Friday before today, so seven days ago on a Friday |
| `next friday` | the start of the first Friday after today, so in seven days on a Friday |
| `3d ago`, `2w ago` | the start of the day that many days or weeks ago |
| `now` | the exact time |
| `2h ago` | the exact time that long ago, for anything with hours or smaller units |

Days count by the calendar in local time, so a clock change doesn't shift the result. A weekday alone, such as
`friday`, is an error that suggests `last friday` and `next friday`. The environment and config files reject relative
dates, because `yesterday` would change its meaning every day. All the dates in one run share one "now".

In tests, `sealeyetest.Location` fixes what local time means and `sealeyetest.Now` fixes the current time. For other
code, the same two fields are `Location` and `Now` in `Invocation`.

## Sizes

A `sealeye.Bytes` counts bytes and takes text such as `512B`, `10MB` and `3KiB`:

| Text | Bytes |
|---|---|
| `512B` | 512 |
| `10MB` | 10,000,000 |
| `3KiB` | 3,072 |

`KB`, `MB`, `GB` and `TB` are powers of 1000, and `KiB`, `MiB`, `GiB` and `TiB` are powers of 1024. Case doesn't
matter. A fraction such as `1.5GB` works if it comes to a whole number of bytes.

The `B` is required, because tools disagree about what `10M` means. `10M` is an error that suggests `10MB` or
`10MiB`, and a number alone is an error that suggests `10B`. Negative sizes and sizes beyond 8 EiB are errors too.

`Min`, `Max` and `Range` work with `Bytes`. Help shows the type as `size`. Help and messages print a size in the
largest unit that holds it exactly, so a default of 10,000,000 shows as `10MB`, and what is printed reads back as the
same size.

## Paths and files

`sealeye.Path` and `sealeye.File` are strings that name a place. Both keep the text as typed, and a relative one is
relative to the directory the program started in. Both work as flags, as arguments, in lists such as `[]sealeye.File`,
and from the environment, config and defaults. A map of them is an error. A shell offers file names for them without a
call to `.Files()`, and help shows the types as `path` and `file`.

A `Path` is checked, if you ask for it, when the input is read. The rules are `Exists`, `Dir`, `NotDir` and `Readable`.
They look through `IO.Files`, so a test checks them in memory. Harbor's `share` can attach a directory of photos:

<!-- harbor: share.go -->
```go
b.Flag(&in.Attach, "attach", "", "a directory of photos to send with them", sealeye.Dir())
```

To list the directory, the handler opens it through `io.Files` and asserts the file to `fs.ReadDirFile`. That works on the disk and in memory.

A path that fails says why, as in `--attach "/notes.txt" is not a directory`. A `Path` with no rule isn't checked. A default that nothing replaces is checked too, after the sources are read, and its message ends in `(from default)`. Completion never checks, so a Tab doesn't wait on the disk.

A `File` is a name that a handler opens when it needs the contents. **It opens lazily.** Reading the input never
touches the file: not to check that it exists, not to create it. A flag that isn't used, or a handler that doesn't get
as far as the file, leaves it alone. The handler calls `in.Src.Open(io)` to read and `in.Dst.Create(io)` to write, and
closes what it gets. A failure arrives from there, as a `*fs.PathError`, not as a usage error. To fail early, declare a
`Path` with `Exists()` instead.

The name `-` means standard input for `Open` and standard output for `Create`. Closing those leaves the stream open. A handler that writes to `-` itself should return `sealeye.None`, because a result it returns would be written to the same stream.
Harbor's `--logbook` is a `File`, and its commands never open it, so even `--logbook -` doesn't read standard input.
Tests supply the files with `sealeyetest.WithFiles` and standard input with `sealeyetest.Stdin`.

## Maps

A `map[string]T` field, where `T` is any single value above, fills from flags such as
`--header x-team=seals --header x-key=abc`. Harbor's `share` takes the headers of a webhook this way:

<!-- harbor: share.go -->
```go
b.Flag(&in.Headers, "header", "", "a header to send with the webhook, as name=value; can be repeated").
	Env("HARBOR_HEADERS")
```

<!-- harbor -->
```console
$ harbor share --webhook https://example.org/hook --header x-team=seals --header x-key=a=b
shared the sightings with https://example.org/hook with x-key=a=b, x-team=seals
```

- Each use adds one entry, split at the first `=`, so a value may contain `=`.
- The first use replaces the default, as for slices. A default map is never written to.
- An environment variable is split at commas, as in `HARBOR_HEADERS=a=1,b=2`. The command line isn't.
- A config file may give a table, as in `[headers]`, or a list of `key=value` entries, and `viperconfig` reads both.
- A value without `=`, an empty key, a key given twice in one source or a value that isn't a valid `T` is a usage
  error that names the entry.

Help shows the type as `key=value` and prints a default in key order, as in `(default env=dev,zone=a)`.

## Naming and relating flags

A flag can have more names. `.Alias("colour")` adds one that help lists beside the first. `.Renamed("old")` keeps a
former name working: using it prints `warning: flag --old is now --new`, and help and completion leave it out.
`.Deprecated(text)` warns with `warning: flag --name is deprecated: text` when the command line uses the flag, and
completion stops offering it. Harbor's `list` renamed `--species` from `--kind` and gives `--min` the alias `--at-least`. Its `share` command shows all of it:
`--to` is an alias, `--url` is the old name of `--webhook`, `--insecure` is deprecated, `--user` and `--password` go
together, and one of `--email` and `--webhook` is required.

Every name fills the same field, so `Exclusive`, `Together` and `AtLeastOne` treat them as one flag. A value from the
environment or config never causes a warning, and `-qq` hides the warnings. A problem with a value names the flag as it
was typed, as in `--at-least "x" is not a whole number`. `App.Check` reports a name that clashes with another flag, and an
empty alias. Completion offers aliases.

![harbor share warns about a renamed and a deprecated flag, asks for a password with the user, and needs a place to send to](images/share.gif)

`b.Exclusive` rejects a command line that uses more than one of the flags. `b.Together("user", "password")` demands all
of them or none, and `b.AtLeastOne("file", "url")` demands one or more. For the last two, a value from the environment
or config counts, as it does for `.Required()`, but a default doesn't. `Exclusive` looks only at the command line. A
broken relationship is reported with the other problems and names the flags. `App.Check` reports unknown names, and a
`Together` or `AtLeastOne` of fewer than two flags. Help and the manual page list all three kinds under "Flag Rules",
and `HelpData` carries them in `Exclusive`, `Together` and `AtLeastOne`.

## A group's default command

Run on its own, a group shows its help. Set `Default` to the name of one of its commands, and the group runs that
command instead. This is also how to get Cobra's command that has subcommands and runs by itself.

<!-- harbor: charts.go -->
```go
return &sealeye.Group{
	Name:     "charts",
	Short:    "work with sea charts",
	Default:  "list",
	Commands: sealeye.Commands{newListCharts(), newFetchCharts()},
}
```

<!-- harbor -->
```console
$ harbor charts
24 charts on board; chart 12 is out of date
```

`harbor charts` and `harbor charts --flag` run `list`, and the group's shared flags reach it. `harbor charts --help` and
`harbor help charts` still show the group, with `(default)` beside `list`. A word that names no command is still a
mistake, with a hint, so `harbor charts fetsh` never runs `list` with an argument.

`App.Check` rejects a default that names no command of the group, is a group, is hidden, or takes arguments. A
deprecated default is fine, and warns on each bare run. `App.Root` is a different thing: it runs when no command is
named, and it takes any other word as its own argument.

## Flags that commands share

When several commands need the same flags, declare them once on the app or a group with `sealeye.Share`. Harbor
shares `--logbook`:

<!-- harbor: logbook.go -->
```go
type Logbook struct {
	File sealeye.File
}

func shareLogbook() *sealeye.SharedFlags {
	return sealeye.Share(func(b *sealeye.Binder, in *Logbook) {
		in.File = "harbor.log"
		b.Flag(&in.File, "logbook", "", "the file of sightings").
			Env("HARBOR_LOGBOOK").
			Config("logbook")
	})
}
```

The app sets `Shared: shareLogbook()`. A command receives the flags by embedding the struct in its input. Sealeye
fills it before the command's `Input` runs:

<!-- harbor: list.go -->
```go
type listInput struct {
	Logbook

	Species string
```

- The flags work before and after the command's name: `harbor --logbook x list` and `harbor list --logbook x`.
- A command that doesn't embed the struct rejects the flags as unknown. Its help leaves them out.
- Under nested groups, a command can embed the shared struct of each one.
- Rules, defaults, `Env`, `Config` and `Suggest` work as they do for a command's own flags.
- `App.Check` reports a shared name that a command, another shared struct or a built-in flag also uses. It also
  reports an embedded struct that Sealeye can't fill. Such a struct has an unexported type, sits behind a
  pointer, or has no group above the command that shares it.

`App.Around` can't read shared values. Give the shared struct a method, and call it from `Run`. Harbor's `list`
calls `in.sightings()`.

## Rules for values

When you declare a flag or argument, put its rules last: `Min`, `Max`, `Range`, `OneOf`, `NotEmpty` or your own
`Check(func(T) error)`. `Each(...)` applies rules to every value of a repeated flag, and
`IfSet(...)` to an optional one held in a pointer. These are some of the flags of `harbor list`:

<!-- harbor: list.go -->
```go
in.Min = 1
b.Flag(&in.Species, "species", "s", "only this species", sealeye.OneOf(allSpecies()...)).
	Env("HARBOR_SPECIES").
	Config("list.species").
	Renamed("kind")
b.Flag(&in.Sites, "site", "", "only this site; can be repeated", sealeye.Each(sealeye.OneOf(allSites()...)))
b.Flag(&in.Min, "min", "m", "only sightings of at least this many seals", sealeye.Min(1)).Alias("at-least")
```

Sealeye reports all problems together, with exit code 2:

<!-- harbor -->
```console
$ harbor log walrus 900
harbor log: <species> "walrus" must be one of: grey, harbor, ringed
harbor log: <count> 900 must be between 1 and 500
Usage: harbor log <species> <count> [flags]
Run 'harbor log --help' for more.
```

To check several values together, set the command's `Validate` function. It runs after each value has passed its
own rules.

## Where a value comes from

The command line, then the environment, then the config file, then the default. Environment
variables and config keys apply only where a flag names them with `Env` or `Config`. An empty
environment variable counts as unset.

## Config files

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

`viperconfig.From(io)` gives `Run` the `*viper.Viper` for settings without a flag. If your app
has its own config type, `viperconfig.Wrap` and `Unwrap` carry that instead.

### Skipping the config file

An app with a `Config` also has `--no-config`. With it the config file isn't opened, and every setting looks absent: flags keep their defaults, `IO.Source` returns an empty source instead of an error, and `viperconfig.From` returns an empty Viper. Its `Setup` doesn't run then, so the defaults it installs are absent and a prerequisite that it checks isn't enforced; a handler that needs one checks it itself. `viperconfig.Unwrap` returns `viperconfig.ErrSkipped`, so a handler with its own config type decides what no config means. A source that the host injected through `Invocation.Source` stays in force; a host that must always have its own settings can remove the flag. `harbor list --no-config` ignores `~/.harbor.toml`. With `EnvPrefix: "HARBOR"`, `HARBOR_NO_CONFIG=1` does the same. A `--config-file` on the line beats the variable, since a flag is more specific than the environment. On the same line the two flags are a usage error when the command runs. Completion doesn't report it, but a completion callback that asks `IO.Source` gets that error and no file is opened. Commands with `NoConfig` don't offer it. `Builtins.NoConfig` renames the flag, and an empty name removes it. `App.Check` reports a declared flag with the same name.

Only programs that import `viperconfig` link Viper.

Next: [Output](output.md)
