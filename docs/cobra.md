# Coming from Cobra

Both examples build the same command: `hello greet <name>`, with a `--times` flag from 1 to 10.

- [In Cobra](#in-cobra)
- [In Sealeye](#in-sealeye)
- [What moved where](#what-moved-where)

## In Cobra

```go
func newGreet() *cobra.Command {
	var times int

	cmd := &cobra.Command{
		Use:   "greet <name>",
		Short: "greet someone",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if args[0] == "" {
				return errors.New("name must not be empty")
			}

			if times < 1 || times > 10 {
				return errors.New("--times must be between 1 and 10")
			}

			for range times {
				fmt.Fprintf(cmd.OutOrStdout(), "Hello, %s!\n", args[0])
			}

			return nil
		},
	}
	cmd.Flags().IntVarP(&times, "times", "n", 1, "how many times")

	return cmd
}
```

## In Sealeye

<!-- hello -->
```go
// greetInput holds the arguments that greet needs. Each run gets a new one.
type greetInput struct {
	Name  string
	Times int
}

func newGreet() *sealeye.Command[greetInput, string] {
	return &sealeye.Command[greetInput, string]{
		Name:  "greet",
		Short: "greet someone",
		// Input says which argument or flag fills each field.
		Input: func(b *sealeye.Binder, in *greetInput) {
			in.Times = 1 // the default
			b.Form(sealeye.Arg(&in.Name, "name", sealeye.NotEmpty()))
			b.Flag(&in.Times, "times", "n", "how many times", sealeye.Range(1, 10))
		},
		// Run gets the filled input and returns the result. Sealeye prints it.
		Run: greet,
	}
}

func greet(_ context.Context, _ *sealeye.IO, in greetInput) (string, error) {
	return strings.Repeat("Hello, "+in.Name+"!\n", in.Times), nil
}
```

## What moved where

| | Cobra | Sealeye |
|---|---|---|
| Flag values | variables, or `cmd.Flags().GetInt("times")` | fields of the input |
| Arguments | `args []string`, which you convert | fields of the same input |
| Checks | code in `RunE` | rules next to each flag or argument |
| Subcommands | `root.AddCommand(newGreet())` | `Commands: sealeye.Commands{newGreet()}` |
| A command with subcommands that also runs by itself | `Run` on the parent | [`Default` on a group](input.md#a-groups-default-command), naming one of its commands |
| What a command produces | it prints | it returns a result, and Sealeye prints it |
| `--json` | you write it | every command with a result has it |
| A command that only does something | `return err` | the result type is `sealeye.None`: `return sealeye.None{}, err` |
| `PersistentFlags` | subcommands inherit them | [shared flags](input.md#flags-that-commands-share), which a command accepts by embedding their struct |
| `PreRun` and `PostRun` | hooks on each command | calls in `Run`, or `App.Around` for every command |

**Why an input struct?** A flag variable keeps its value between runs, so one test can change the next. Each run
gets a new input, which prevents that. `Run` is also an ordinary function: a test can call `greet` with any
`greetInput`.

**Why return the result?** Sealeye can then print it as text or JSON. A test can compare it without parsing text.
Start with a string. When a script needs the parts, [use a struct](../README.md#when-to-return-a-struct).

Next: [Input](input.md)
