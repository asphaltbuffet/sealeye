package sealeye

import (
	"context"
	"testing"
)

func TestNothingIsOfferedAfterDashes(t *testing.T) {
	t.Parallel()

	type in struct {
		File string
		Rest []string
	}

	app := &App{Name: "demo", Commands: Commands{&Command[in, None]{
		Name: "run", Short: "run it",
		Input: func(b *Binder, in *in) {
			b.Form(Arg(&in.File, "file"))
			b.AfterDashes(&in.Rest, "program args")
		},
		Run: func(context.Context, *IO, in) (None, error) { return None{}, nil },
	}}}

	got, _, err := completeWords(t, app, "run", "main.go", "--", "")
	if err != nil {
		t.Fatal(err)
	}

	wantValues(t, got, false)

	got, _, err = completeWords(t, app, "run", "main.go", "")
	if err != nil {
		t.Fatal(err)
	}

	wantValues(t, got, false, "--help", "--plain", "--quiet", "--version")
}
