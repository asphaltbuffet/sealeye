# Environment and config values for arguments

Sealeye does not fill a positional argument from the environment or a config file. Only flags
have `Env` and `Config`.

## Why this is out of scope

A flag already does it. A value that may come from elsewhere can be a flag:

```go
b.Flag(&in.Site, "site", "", "the site").Env("HARBOR_SITE").Config("site").Required()
```

A flag's name says which value it is, wherever the value comes from. An argument is known only
by its position, so another source for it changes how the rest of the line reads:

- A command with several `Form`s picks one by counting the arguments typed. A value from the
  environment would make that count ambiguous.
- If the environment could fill the first argument, a single typed word might be the first or
  the second.

The one thing this leaves out is that an app ported from Kong, which relies on it, has to ask
its users for `--name value` where they typed a bare word.

## Prior requests

- #27: "Gap: environment and config values for arguments"
