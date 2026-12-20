# Input

A command's `Input` function says which flags and arguments fill the fields of a struct, the input. Sealeye converts
and checks the values, then passes the filled struct to `Run`. Each run gets a new one.

- [Flags and arguments](#flags-and-arguments)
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

The type of a field decides what a flag or argument accepts: a string, boolean, number, `time.Duration`, or a type
with an `UnmarshalText` method. The value that a field already has is its default, like `in.Site` here.

| To get | Use |
|---|---|
| A flag that can be repeated | a slice field |
| A flag that may be absent, which differs from zero | a pointer field |
| A flag that counts its uses, such as `-vvv` | `b.Count` |
| A flag that must be set | `.Required()` |
| Flags that can't be used together | `b.Exclusive("one", "other")` |
| An argument that may be left out | `.Optional()` |
| An argument that takes one or more values | `sealeye.Args`, which comes last |
| A command that accepts different numbers of arguments | one `b.Form` for each number |

`Input` runs often, also for help and completion. It must do nothing but declare.

## Rules for values

When you declare a flag or argument, put its rules last: `Min`, `Max`, `Range`, `OneOf`, `NotEmpty` or your own
`Check(func(T) error)`. `Each(...)` applies rules to every value of a repeated flag, and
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

Only programs that import `viperconfig` link Viper.

Next: [Output](output.md)
