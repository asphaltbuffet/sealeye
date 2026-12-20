package sealeye_test

import (
	"context"
	"fmt"
	"io"

	"github.com/asphaltbuffet/sealeye"
)

type aocInput struct {
	URL        string
	Year, Day  int
	Language   string
	ForceInput bool
}

type addResult struct {
	Title    string `json:"title"`
	Language string `json:"language,omitempty"`
}

func (r addResult) WriteText(w io.Writer) error {
	_, err := fmt.Fprintf(w, "added %s\n", r.Title)

	return err
}

func runAoC(_ context.Context, _ *sealeye.IO, in aocInput) (addResult, error) {
	title := in.URL
	if title == "" {
		title = fmt.Sprintf("%d day %d", in.Year, in.Day)
	}

	return addResult{Title: title, Language: in.Language}, nil
}

func newAoC() *sealeye.Command[aocInput, addResult] {
	return &sealeye.Command[aocInput, addResult]{
		Name:     "aoc",
		Short:    "add an Advent of Code puzzle",
		Examples: []string{"add aoc 2015 1 --lang go"},
		Input: func(b *sealeye.Binder, in *aocInput) {
			b.Form(sealeye.Arg(&in.URL, "url"))
			b.Form(
				sealeye.Arg(&in.Year, "year", sealeye.Min(2015)),
				sealeye.Arg(&in.Day, "day", sealeye.Range(1, 25)),
			)
			b.Flag(&in.Language, "lang", "l", "solution language").Env("DEMO_LANGUAGE").Config("language")
			b.Flag(&in.ForceInput, "force-input", "I", "overwrite existing input file")
		},
		Run: runAoC,
	}
}

// newTestApp returns a valid app with one nested command, "add aoc".
func newTestApp() *sealeye.App {
	return &sealeye.App{
		Name:      "demo",
		Short:     "a demonstration",
		EnvPrefix: "DEMO",
		Config:    noFile(),
		Commands: sealeye.Commands{
			&sealeye.Group{Name: "add", Short: "add an exercise", Commands: sealeye.Commands{newAoC()}},
		},
	}
}

// oneCommand returns an app whose only command is "demo do" with the given input.
func oneCommand[In any](input func(*sealeye.Binder, *In)) *sealeye.App {
	return &sealeye.App{Name: "demo", EnvPrefix: "DEMO", Config: noFile(), Commands: sealeye.Commands{doCommand(input)}}
}

func doCommand[In any](input func(*sealeye.Binder, *In)) *sealeye.Command[In, string] {
	return &sealeye.Command[In, string]{
		Name:  "do",
		Short: "do it",
		Input: input,
		Run:   func(context.Context, *sealeye.IO, In) (string, error) { return "done", nil },
	}
}

// noFile is the config of an app whose file doesn't exist.
func noFile() *sealeye.Config {
	return &sealeye.Config{Open: func(string, func(string) (string, bool)) (sealeye.Source, error) {
		return mapSource{}, nil
	}}
}
