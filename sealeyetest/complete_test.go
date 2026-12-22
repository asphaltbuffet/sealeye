package sealeyetest_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/sealeyetest"
)

type pickInput struct{ Lang, Runner, File string }

func pickApp(suggest sealeye.SuggestFunc) *sealeye.App {
	p := new(program)

	return p.app(&sealeye.Command[pickInput, string]{
		Name: "pick", Short: "pick it",
		Input: func(b *sealeye.Binder, in *pickInput) {
			b.Flag(&in.Lang, "lang", "", "", sealeye.OneOf("go", "py"))
			b.Flag(&in.Runner, "runner", "", "").Suggest(suggest)
			b.Flag(&in.File, "file", "", "").Files()
		},
		Run: func(context.Context, *sealeye.IO, pickInput) (string, error) { return "", nil },
	})
}

func runners(_ context.Context, io *sealeye.IO) ([]sealeye.Suggestion, error) {
	source, err := io.Source()
	if err != nil {
		return nil, err
	}

	value, _, _ := source.Lookup("runners")

	suggestions := make([]sealeye.Suggestion, len(value.Strings))
	for i, s := range value.Strings {
		suggestions[i] = sealeye.Suggestion{Value: s}
	}

	return suggestions, nil
}

func TestComplete(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		line  string
		want  []string
		files bool
	}{
		{line: "", want: []string{"add", "completion", "pick", "help"}},
		{line: "p", want: []string{"pick"}},
		{line: "pick --lang ", want: []string{"go", "py"}},
		{line: "pick --lang g", want: []string{"go"}},
		{line: "pick --lang 'g'", want: []string{"go"}},
		{line: "pick --lang=g", want: []string{"--lang=go"}},
		{line: "pick --runner ", want: []string{"fast one", "slow"}},
		{line: "pick --runner 'fast 'o", want: []string{"fast one"}},
		{line: "pick --file ", files: true},
	} {
		got := sealeyetest.Complete(t, pickApp(runners), tt.line, sealeyetest.Config("runners", "fast one", "slow"))
		if !slices.Equal(got.Values, tt.want) || got.Files != tt.files {
			t.Errorf("%q: got %+v, want %q", tt.line, got, tt.want)
		}
	}
}

func TestCompleteMistakes(t *testing.T) {
	t.Parallel()

	broken := func(context.Context, *sealeye.IO) ([]sealeye.Suggestion, error) { return nil, errors.New("boom") }

	wantFailure(t, record(t, func(t testing.TB) { sealeyetest.Complete(t, pickApp(broken), "pick --runner ") }),
		`"pick --runner "`, "suggesting values for --runner: boom")
	wantFailure(t, record(t, func(t testing.TB) { sealeyetest.Complete(t, pickApp(broken), "pick 'x") }), "quote")

	app := pickApp(broken)
	app.Builtins = &sealeye.Builtins{}

	wantFailure(t, record(t, func(t testing.TB) { sealeyetest.Complete(t, app, "p") }), "has no completion")
}

func TestCheckNeverSuggests(t *testing.T) {
	t.Parallel()

	sealeyetest.Check(t, func() *sealeye.App {
		return pickApp(func(context.Context, *sealeye.IO) ([]sealeye.Suggestion, error) {
			t.Error("Check called a Suggest function")

			return nil, nil
		})
	})
}
