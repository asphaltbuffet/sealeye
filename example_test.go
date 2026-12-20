package sealeye_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/asphaltbuffet/sealeye"
)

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

func newHello() *sealeye.App {
	return &sealeye.App{
		Name:     "hello",
		Short:    "a friendly program",
		Commands: sealeye.Commands{newGreet()},
	}
}

type greeting struct {
	Lines []string `json:"lines"`
}

// WriteText prints the result when the user doesn't ask for JSON.
func (g greeting) WriteText(w io.Writer) error {
	_, err := fmt.Fprintln(w, strings.Join(g.Lines, "\n"))

	return err
}

func greetLines(_ context.Context, _ *sealeye.IO, in greetInput) (greeting, error) {
	return greeting{Lines: slices.Repeat([]string{"Hello, " + in.Name + "!"}, in.Times)}, nil
}

// newHelloStruct is newHello after its result became a struct.
func newHelloStruct() *sealeye.App {
	text := newGreet()

	return &sealeye.App{Name: "hello", Short: "a friendly program", Commands: sealeye.Commands{
		&sealeye.Command[greetInput, greeting]{
			Name: text.Name, Short: text.Short, Input: text.Input, Run: greetLines,
		},
	}}
}

// A program calls Main(newHello()). This runs the same app without a process.
func Example() {
	newHello().Invoke(context.Background(), sealeye.Invocation{
		Args:   []string{"greet", "Ada", "--times", "2"},
		Stdout: os.Stdout,
	})

	// Output:
	// Hello, Ada!
	// Hello, Ada!
}

func ExampleIO_Tasks() {
	app := &sealeye.App{Name: "hello", Commands: sealeye.Commands{
		&sealeye.Command[sealeye.None, sealeye.None]{
			Name: "work",
			Run: func(ctx context.Context, io *sealeye.IO, _ sealeye.None) (sealeye.None, error) {
				return sealeye.None{}, io.Tasks(ctx, func(_ context.Context, list *sealeye.TaskList) error {
					one, two := list.Add("Part 1"), list.Add("Part 2")
					one.Start()
					one.Done("280")
					two.Start()
					two.Fail("got 9, expected 8")

					return nil
				})
			},
		},
	}}

	// Without a terminal, progress is plain lines on stderr.
	app.Invoke(context.Background(), sealeye.Invocation{Args: []string{"work"}, Stderr: os.Stdout})

	// Output:
	// Part 1
	// Part 1: done (280)
	// Part 2
	// Part 2: failed (got 9, expected 8)
}
