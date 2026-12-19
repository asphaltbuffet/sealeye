package sealeye_test

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/asphaltbuffet/sealeye"
)

type greetInput struct {
	Name  string
	Times int
}

type greeting struct {
	Lines []string `json:"lines"`
}

func (g greeting) WriteText(w io.Writer) error {
	for _, line := range g.Lines {
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}

	return nil
}

func newGreet() *sealeye.Command[greetInput, greeting] {
	return &sealeye.Command[greetInput, greeting]{
		Name:     "greet",
		Short:    "greet someone",
		Examples: []string{"greet Ada --times 2"},
		Input: func(b *sealeye.Binder, in *greetInput) {
			in.Times = 1
			b.Form(sealeye.Arg(&in.Name, "name", sealeye.NotEmpty()))
			b.Flag(&in.Times, "times", "n", "how many times", sealeye.Range(1, 10)).Env("HELLO_TIMES")
		},
		Run: greet,
	}
}

func greet(_ context.Context, io *sealeye.IO, in greetInput) (greeting, error) {
	io.Status("greeting %s", in.Name)

	var g greeting
	for range in.Times {
		g.Lines = append(g.Lines, "Hello, "+in.Name+"!")
	}

	return g, nil
}

func newHello() *sealeye.App {
	return &sealeye.App{
		Name:      "hello",
		Short:     "a friendly program",
		EnvPrefix: "HELLO",
		Commands:  []sealeye.Node{newGreet()},
	}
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
