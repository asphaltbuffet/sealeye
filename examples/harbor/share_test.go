package main

import (
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye/sealeyetest"
)

func TestShare(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, line     string
		opts           []sealeyetest.Option
		code           int
		stdout, stderr string
	}{
		{name: "by email", line: "share --email me@example.org", stdout: "shared the sightings with me@example.org\n"},
		{
			name:   "the alias of --email",
			line:   "share --to me@example.org",
			stdout: "shared the sightings with me@example.org\n",
		},
		{
			name: "to a webhook", line: "share --webhook https://example.org/hook --user ann --password x",
			stdout: "shared the sightings with https://example.org/hook as ann\n",
		},
		{
			name: "password from the environment", line: "share --webhook https://example.org/hook --user ann",
			opts:   []sealeyetest.Option{sealeyetest.Env("HARBOR_PASSWORD", "x")},
			stdout: "shared the sightings with https://example.org/hook as ann\n",
		},
		{
			name: "the old name --url", line: "share --url https://example.org/hook",
			stdout: "shared the sightings with https://example.org/hook\n",
			stderr: "warning: flag --url is now --webhook\n",
		},
		{
			name: "the deprecated --insecure", line: "share --email me@example.org --insecure",
			stdout: "shared the sightings with me@example.org\n",
			stderr: "warning: flag --insecure is deprecated: webhooks must use https\n",
		},
		{
			name:   "headers, in name order",
			line:   "share --webhook https://example.org/hook --header b=2 --header a=x=y",
			stdout: "shared the sightings with https://example.org/hook with a=x=y, b=2\n",
		},
		{
			name: "headers from the environment", line: "share --webhook https://example.org/hook",
			opts:   []sealeyetest.Option{sealeyetest.Env("HARBOR_HEADERS", "a=1,b=2")},
			stdout: "shared the sightings with https://example.org/hook with a=1, b=2\n",
		},
		{
			name: "a header without a value", line: "share --email me@example.org --header oops", code: 2,
			stderr: `--header "oops" is not key=value`,
		},
		{
			name: "nowhere to send them", line: "share", code: 2,
			stderr: "at least one of --email and --webhook is required",
		},
		{
			name: "a user without a password", line: "share --email me@example.org --user ann", code: 2,
			stderr: "--user and --password must be used together",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := sealeyetest.Run(t, newHarbor(), test.line, test.opts...)
			if got.Code != test.code || got.Stdout != test.stdout || !strings.Contains(got.Stderr, test.stderr) {
				t.Errorf("got %+v", got)
			}
		})
	}
}

func TestShareAttachChecksTheDirectory(t *testing.T) {
	t.Parallel()

	memory := sealeyetest.NewFiles(map[string]string{
		"/photos/seal.jpg": "", "/photos/pup.jpg": "", "/photos/raw/seal.raw": "",
		"/one/seal.jpg": "", "/notes.txt": "",
	})
	files := sealeyetest.WithFiles(memory)

	tests := []struct {
		name, line, stdout, stderr string
		code                       int
	}{
		{name: "a directory", line: "share --email me@example.org --attach /photos",
			stdout: "shared the sightings with me@example.org with 2 photos from /photos\n"},
		{name: "a single photo", line: "share --email me@example.org --attach /one",
			stdout: "shared the sightings with me@example.org with 1 photo from /one\n"},
		{name: "a file", line: "share --email me@example.org --attach /notes.txt", code: 2,
			stderr: "--attach"},
		{name: "nothing there", line: "share --email me@example.org --attach /nope", code: 2,
			stderr: "does not exist"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := sealeyetest.Run(t, newHarbor(), test.line, files)
			if got.Code != test.code || got.Stdout != test.stdout || !strings.Contains(got.Stderr, test.stderr) {
				t.Errorf("got %+v", got)
			}
		})
	}
}

func TestLogbookIsNotOpenedByTheCommands(t *testing.T) {
	t.Parallel()

	// A File is opened only when a handler asks, and these handlers never do, so
	// even "-" leaves standard input alone.
	got := sealeyetest.Run(t, newHarbor(), "list --logbook -", sealeyetest.Stdin("never read"),
		sealeyetest.WithFiles(sealeyetest.NewFiles(nil)))
	if got.Code != 0 {
		t.Errorf("got %+v", got)
	}
}
