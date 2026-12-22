# Prompts

A command's `Run` function can ask the person at the terminal for a value:

| Method | Asks for | An empty line means |
|---|---|---|
| `io.Ask` | a line of text | the default you pass |
| `io.Confirm` | yes or no | no |
| `io.Secret` | a line of text that isn't shown | an empty string |
| `io.Choose` | one of a list | nothing; it asks again |

![harbor log warns about a large count and asks for confirmation](images/log.gif)

<!-- harbor: log.go -->
```go
ok, err := io.Confirm(ctx, fmt.Sprintf("Log %d seals?", in.Count), "yes")
if err != nil {
	return logResult{}, err
}
```

Questions go to stderr, which keeps them out of the result.

## Without a terminal

Without a terminal, each method returns an error. The method's last parameter names the flag that supplies the same
value. The error suggests that flag:

<!-- harbor -->
```console
$ harbor log grey 80
warning: 80 is a lot of seals for one sighting
harbor log: cannot ask "Log 80 seals?" without a terminal; use --yes
Usage: harbor log <species> <count> [flags]
Run 'harbor log --help' for more.
```

You connect the flag to the question: declare the flag, and if it isn't set, ask. If there is no such flag, pass an
empty name.

## Choices

`io.Choose` offers a numbered list and returns the item chosen. `harbor log --pick` asks for the site this way:

![harbor log --pick offers the sites and takes a number](images/choose.gif)

<!-- harbor: log.go -->
```go
site, err := io.Choose(ctx, "Which site?", allSites(), "site")
```

The answer is the number or the name. If a name is itself a number, the name wins. An empty or unknown answer asks
again. An empty list is an error. Like the other prompts, it reads a line, so arrow keys and choosing several items
aren't supported.

## Secrets

Don't offer a flag for a secret, because other users can see a program's flags. `harbor login` reads an
environment variable instead. It checks `io.Interactive()` so that its error can name that variable:

<!-- harbor: login.go -->
```go
token, ok := io.Getenv("HARBOR_TOKEN")
if !ok || token == "" {
	if !io.Interactive() {
		return sealeye.None{}, sealeye.Usagef("there is no terminal to ask for a token; set HARBOR_TOKEN")
	}

	var err error
	if token, err = io.Secret(ctx, "Access token", ""); err != nil {
		return sealeye.None{}, err
	}
}
```

In a test, `sealeyetest.Answer` [answers the question](testing.md#prompts).

Next: [Testing](testing.md)
