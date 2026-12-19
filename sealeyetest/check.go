// Package sealeyetest tests command-line tools built with sealeye.
//
// [Check] tests every command's definition in one line. [Parse] tests what a
// command line means, and [Run] tests a whole run. [IO] lets a test call a
// handler directly. A run sees an empty environment, no config and no terminal
// unless an [Option] says otherwise.
package sealeyetest

import (
	"io"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

// Check fails the test for every mistake in the app's definition: name clashes,
// missing help text, examples that don't parse and help that can't be shown. It
// never runs a command or opens a config file.
func Check(t testing.TB, newApp func() *sealeye.App) {
	t.Helper()

	app := newApp()

	if errs := app.Check(); len(errs) > 0 {
		for _, err := range errs {
			t.Errorf("%v", err)
		}

		return
	}

	for _, page := range app.Pages() {
		checkPage(t, app, page)
	}
}

func checkPage(t testing.TB, app *sealeye.App, page sealeye.HelpData) {
	t.Helper()

	if page.Short == "" && !page.Hidden {
		t.Errorf("%s: missing Short", page.Path)
	}

	write := app.Help
	if write == nil {
		write = sealeye.WriteHelp
	}

	if err := write(io.Discard, page); err != nil {
		t.Errorf("%s: help: %v", page.Path, err)
	}

	for _, example := range page.Examples {
		args, err := split(strings.TrimPrefix(example, app.Name+" "))
		if err == nil {
			_, err = app.Resolve(t.Context(), newSettings(nil).invocation(t, true, args, new(Output)))
		}

		if err != nil {
			t.Errorf("%s: example %q: %v", page.Path, example, err)
		}
	}
}
