# A file's contents as a value

Sealeye does not fill a flag or argument with the contents of a file. There is no `@file`
syntax inside a value, and no value type that reads a file while the input is filled.

## Why this is out of scope

`sealeye.File` already covers the need. A command declares something like `--body-file`, and
the handler calls `Open` and reads it. `-` means standard input, and it works with in-memory
files in tests. A contents type would save only those few lines.

`@file` would also give ordinary text a second meaning: a value such as `@alice` would need
an escape or a per-flag opt-in.

The one thing this leaves out is that validation rules cannot check a file's contents. The
handler checks them itself.

Response files (`@args.txt` expanding to arguments, #46) are a separate request and this
decision does not cover them.

## Prior requests

- #28: "Gap: reading a value from a file"
