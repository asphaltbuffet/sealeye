# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).


## [0.3.0] - 2026-12-26

### Added

- A result can carry warnings. `sealeye.Warnings` is a list to put in it, which `--json` never encodes as `null`, and `sealeye.WriteWarning` prints a line as `io.Warn` does. [#80]

### Fixed

- A directory opened from `sealeyetest.Files` can be listed with `fs.ReadDirFile`, as on a disk. Other implementations of `sealeye.Files` are now expected to return an `fs.ReadDirFile` for a directory. Its entries are in no promised order, so sort them if the order matters. [#75]
- `Min`, `Max` and `Range` reject NaN. A float flag or argument given `nan` used to pass these rules. [#78]

[0.3.0]: https://github.com/asphaltbuffet/sealeye/compare/v0.2.0...v0.3.0


## [0.2.0] - 2026-12-23

### Added

- The `sealeyedoc` package writes reference documentation for `go generate`: Markdown and ReST pages, one for each command and group, and one YAML or JSON file for the whole app. Hidden commands and flags are left out, and the output holds no dates. [#23]
- `Binder.AfterDashes` keeps the arguments after `--` in a field of their own, unread and in order, for a command that starts another program. They do not count when argument shapes are matched, the usage line shows them, and an unknown flag on such a command says to put it after `--`. Completion offers nothing after `--`. [#11]
- Every app with a `Config` has a built-in `--no-config` flag, and `HARBOR_NO_CONFIG` style variables, that skip the config file for one run. `IO.Source` then returns an empty `sealeye.EmptySource`, `viperconfig.From` returns an empty Viper and `viperconfig.Unwrap` returns `viperconfig.ErrSkipped`. A source that the host injected stays in force. `Builtins.NoConfig` renames or removes the flag, and it cannot be used with the flag that chooses a config file. [#9]
- A group can name one of its commands in `Group.Default`, and `harbor charts` then runs it. A word that names no command is still an error, and `App.Check` rejects a default that is missing, a group, hidden or takes arguments. [#26]
- A command reads and writes files through `io.Files`, so that a test can fake them. A program uses the disk and relative paths mean the directory it started in; `sealeyetest.WithFiles` supplies `sealeyetest.NewFiles`, which keeps files in memory and fails where the disk does. [#40]
- `sealeye.Path` and `sealeye.File` are value types for places on disk. A `Path` can be checked with `Exists`, `Dir`, `NotDir` and `Readable`, through `IO.Files`, including a default that nothing replaces. A `File` is opened lazily, by `Open` or `Create` in the handler, and `-` means standard input or output. Both make a shell offer file names, and both run in memory under `sealeyetest`. [#45]

[0.2.0]: https://github.com/asphaltbuffet/sealeye/compare/v0.1.0...v0.2.0


## [0.1.0] - 2026-12-22

### Added

- `sealeye.Commands`, the list of commands in an app or group
- `App.Shared` and `Group.Shared` declare flags once with `sealeye.Share`. A command accepts them by embedding their struct. [#7]
- `.Negatable()` lets a boolean flag be turned off with `--no-name`. Help shows it as `--[no-]name`, and completion offers both forms. [#10]
- `.Placeholder("DATE")` names a flag's value in help and the manual page, instead of its type. [#14]
- `sealeye.Section("Title", commands...)` lists commands under their own heading in help and the manual page. `HelpData.Sections` carries them to a custom help. [#13]
- An unknown flag or command that starts a real name lists up to three of them, as in `unknown flag --verb (did you mean --verbose or --verbatim?)`. [#16]
- A `time.Duration` also takes days and weeks, as in `2w1d`, and help prints durations without zero parts: `2w` instead of `336h0m0s`. [#19]
- A `time.Time` takes `2026-12-20` and `2026-12-20 15:04` in local time, as well as RFC 3339, from every source. Help shows its type as `date`. `sealeyetest.Location` fixes the local time zone in tests. [#18]
- On the command line, a `time.Time` takes relative dates such as `yesterday`, `last friday` and `2h ago`. The environment and config files reject them. `sealeyetest.Now` fixes the current time in tests. [#20]
- `.Alias`, `.Deprecated` and `.Renamed` give a flag more names or a warning. Every name fills the same field, and a renamed flag's old name works but stays out of help and completion. [#12]
- `b.Together` and `b.AtLeastOne` declare flags that are set all together or at least one of which is set. Help and the manual page show them and `b.Exclusive`, and `HelpData` carries all three. [#15]
- `sealeye.Bytes` is a size in bytes that takes `512B`, `10MB` and `3KiB` from every source, and `1.5GB` if it comes to whole bytes. `KB` is 1000 bytes and `KiB` is 1024. The `B` is required, so `10M` is an error that suggests `10MB` or `10MiB`. Help shows the type as `size`, and `Min`, `Max` and `Range` print sizes with units. [#21]
- `io.Choose` asks for one of a list of choices, by number or by name, and asks again after an empty or unknown answer. Without a terminal it returns a usage error that names the flag, and `sealeyetest.Answer` can answer it. [#22]
- A flag can fill a `map[string]T`, as in `--label env=prod --label tier=web`. Each use adds one entry, split at the first `=`, and the first use replaces the default. An environment variable is split at commas, and a config table fills the flag through `viperconfig`. A value without `=`, an empty key or a key given twice is a usage error. Help shows the type as `key=value`. [#17]

### Changed

- **Breaking:** `sealeye.Node` is now `sealeye.CommandOrGroup`. Lists of commands can use `sealeye.Commands`
- **Breaking:** a `Suggest` function returns `[]sealeye.Suggestion{Value, Help}` instead of `[]string`. Zsh and fish show `Help` beside the value. [#8]
- `Source.Lookup` returns an error as a third result, so that a source can say a setting is set but unusable. `viperconfig` uses it to reject a table or list inside a map flag's table. A custom `Source` has to return `nil` as that result. [#17]

[0.1.0]: https://github.com/asphaltbuffet/sealeye/releases/tag/v0.1.0

