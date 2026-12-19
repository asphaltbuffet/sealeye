package sealeyetest

import (
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

// Completion is what a shell offers when someone presses Tab.
type Completion struct {
	Values []string // in the order of the app's definition
	Files  bool     // the shell offers file names instead
}

// Complete presses Tab at the end of line. After a space, that asks for the next
// word. A Suggest function that fails, fails the test.
func Complete(t testing.TB, app *sealeye.App, line string, opts ...Option) Completion {
	t.Helper()

	names := builtinNames(app)

	if names.Completion == "" {
		t.Fatalf("the app %s has no completion", app.Name)
	}

	// The extra letter makes a word of what follows the last space.
	words, err := split(line + "x")
	if err != nil {
		t.Fatalf("%q: %v", line, err)
	}

	last := len(words) - 1
	words[last] = strings.TrimSuffix(words[last], "x")

	var out Output

	s := newSettings(opts)
	s.checkConfig(t, app)

	args := append([]string{"__complete", "fish"}, words...)
	if outcome := app.Invoke(t.Context(), s.invocation(t, app.Config != nil, args, &out)); outcome.Err != nil {
		t.Errorf("%q: %v", line, outcome.Err)
	}

	kind, list, _ := strings.Cut(out.Stdout.String(), "\n")
	found := Completion{Files: kind == ":files"}

	for text := range strings.Lines(list) {
		// The shell leaves out what doesn't fit.
		if value, _, _ := strings.Cut(text, "\t"); strings.HasPrefix(value, words[last]) {
			found.Values = append(found.Values, value)
		}
	}

	return found
}
