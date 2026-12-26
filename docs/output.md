# Output

Sealeye prints a command's result to stdout. Messages, progress and prompts go to stderr, so a pipe receives
only the result.

- [Text and JSON](#text-and-json)
- [Colour and tables](#colour-and-tables)
- [Status and warnings](#status-and-warnings)
- [Quiet and JSON](#quiet-and-json)
- [Errors and exit codes](#errors-and-exit-codes)

## Text and JSON

A result is a string, or a type with the method `WriteText(io.Writer) error`. `WriteText` makes the text. The
JSON field tags shape what `--json` prints. A command with nothing to report returns `sealeye.None`.

<!-- harbor -->
```console
$ harbor list --species grey
DATE        SITE        SPECIES  COUNT
2026-05-02  north-pier  grey     14
2026-05-03  kelp-point  grey     31

$ harbor list --species grey --json
{
  "sightings": [
    {
      "date": "2026-05-02",
      "site": "north-pier",
      "species": "grey",
      "count": 14
    },
    {
      "date": "2026-05-03",
      "site": "kelp-point",
      "species": "grey",
      "count": 31
    }
  ]
}
```

## Colour and tables

`Paint` gives a result's text the look of the app's `UI`. `NewTable` lines up its columns:

![A table of sightings, with a bold header and coloured site names](images/list.gif)

<!-- harbor: survey.go -->
```go
func (r surveyResult) WriteText(w io.Writer) error {
	paint := sealeye.Paint(w)
	table := sealeye.NewTable(w)

	for _, s := range r.Sites {
		role, mark, text := sealeye.RoleGood, "✓", fmt.Sprintf("%d seals", s.Seals)
		if s.Error != "" {
			role, mark, text = sealeye.RoleError, "✗", s.Error
		}

		table.Row(paint(role, mark)+" "+s.Site, paint(role, text))
	}

	if err := table.Flush(); err != nil {
		return err
	}

	return r.Warnings.Print(w)
}
```

The roles are `RoleHeading`, `RoleName`, `RoleMuted`, `RoleWarning`, `RoleError` and `RoleGood`. Where
colour isn't allowed, the text stays plain, so you have nothing to check. Pass both functions the `w` that
`WriteText` received. If you pass a writer that wraps it, the text is plain.

If a result does its own styling, with Lip Gloss for example, check `ColorAllowed(w)` first. In a test,
`sealeyetest.Marked()` shows styles as marks, such as `«good:14 seals»`.

## Status and warnings

`io.Status` prints a line about what is happening. `io.Warn` prints one that starts with `warning: `. Both go
to stderr. To show progress, see [Progress](progress.md).

Some warnings are part of what a command found out, so a script needs them too. `io.Warn` doesn't suit those,
because `--json` leaves them out. Put them in the result instead, as `harbor survey` does:

<!-- harbor: survey.go -->
```go
type surveyResult struct {
	Sites    []siteCount      `json:"sites"`
	Warnings sealeye.Warnings `json:"warnings"`
}
```

`r.Warnings.Print(w)` in `WriteText` prints each one as `io.Warn` does, and `--json` lists them, as `[]` when
there are none. To print one warning next to what it is about, use `sealeye.WriteWarning(w, text)`. Make
`Warnings` a named field: a result that embeds it would encode as the list alone.

Use `io.Warn` for a warning about the run itself, such as a chart that is out of date while others download. Don't
send one warning both ways. Result warnings follow the result: `-qq` hides them in text, and `--json` keeps them.

## Quiet and JSON

| Output | normal | `-q` | `-qq` |
|---|---|---|---|
| Progress and status | shown | hidden | hidden |
| Warnings | shown | shown | hidden |
| Result as text | shown | shown | hidden |
| Result with `--json` | shown | shown | shown |
| Errors | shown | shown | shown |

`--json` also hides progress and status lines, and prints errors as a JSON object on stderr. With
`EnvPrefix: "HELLO"`, the variables `HELLO_QUIET`, `HELLO_JSON` and `HELLO_PLAIN` work too.

## Sections in help

Help lists commands alphabetically under one heading. A section gives some of them a heading of their own. It changes
only how help looks: the command is still `harbor list`, and routing, hints and completion ignore sections. Sections
work in an app and in a group, and appear in the order you declare them. Commands outside a section stay under
"Available Commands", after the sections.

<!-- harbor: main.go -->
```go
Commands: sealeye.Commands{
	sealeye.Section("Sightings", newList(), newSurvey(), newLog(), newShare(), newScope()),
	newCharts(),
	newLogin(),
},
```

A section whose commands are all hidden isn't shown. `App.Check` rejects a section without a title and a section
inside a section. `HelpData.Sections` carries them to a custom `App.Help`, and the manual page names the section of each
command.

## Errors and exit codes

| Case | Printed to stderr | Code |
|---|---|---|
| Success | nothing | 0 |
| The command returns an error | the message | 1 |
| Wrong flags or arguments, or `sealeye.Usagef(...)` | the problems and a usage line | 2 |
| `sealeye.WithCode(n, err)` | the message | n |
| `sealeye.KeepResult(err)` | the message; the result is printed too | 1, or the code in `err` |
| `sealeye.Exit(n)` | nothing; the result is still printed | n |
| Ctrl+C | nothing | 130 |

If part of the work succeeded, use `KeepResult`. `harbor survey` uses it to print its counts as well as an error:

<!-- harbor: survey.go -->
```go
// The other counts are still good, so print them too.
return result, sealeye.KeepResult(fmt.Errorf("%d of %d sites failed", failed, len(todo)))
```

Next: [Progress](progress.md)
