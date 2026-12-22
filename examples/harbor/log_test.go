package main

import (
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye/sealeyetest"
)

func TestLog(t *testing.T) {
	t.Parallel()

	const question = "Log 80 seals?"

	tests := []struct {
		name, line     string
		opts           []sealeyetest.Option
		code           int
		stdout, stderr string
	}{
		{
			name: "a usual count", line: "log grey 3 --site sandbar",
			stdout: "logged 3 grey seals at sandbar\n",
		},
		{
			name: "one seal", line: "log ringed 1",
			stdout: "logged 1 ringed seal at north-pier\n",
		},
		{
			name: "many, with --yes", line: "log grey 80 --yes",
			stdout: "logged 80 grey seals at north-pier\n", stderr: "warning: 80 is a lot of seals for one sighting\n",
		},
		{
			name:   "many, confirmed",
			line:   "log grey 80",
			opts:   []sealeyetest.Option{sealeyetest.Answer(question, "yes")},
			stdout: "logged 80 grey seals at north-pier\n",
			stderr: "warning: 80 is a lot of seals for one sighting\n",
		},
		{
			name: "many, declined", line: "log grey 80", opts: []sealeyetest.Option{sealeyetest.Answer(question, "no")},
			code:   1,
			stdout: "nothing logged\n", stderr: "warning: 80 is a lot of seals for one sighting\n",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := sealeyetest.Run(t, newHarbor(), test.line, test.opts...)
			if got.Code != test.code || got.Stdout != test.stdout || got.Stderr != test.stderr {
				t.Errorf("got %+v", got)
			}
		})
	}
}

// With nobody to ask, the error names the flag that answers the question.
func TestLogInAPipe(t *testing.T) {
	t.Parallel()

	got := sealeyetest.Run(t, newHarbor(), "log grey 80")
	if got.Code == 0 || got.Stdout != "" || !strings.Contains(got.Stderr, "--yes") {
		t.Errorf("got %+v", got)
	}
}

func TestLogChecksItsArguments(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"log":              "species",
		"log walrus 3":     "must be one of",
		"log grey 0":       "between 1 and 500",
		"log grey several": "several",
	}

	for line, want := range tests {
		got := sealeyetest.Run(t, newHarbor(), line)
		if got.Code != 2 || !strings.Contains(got.Stderr, want) || strings.Contains(got.Stderr, "unknown command") {
			t.Errorf("%s: got %+v", line, got)
		}
	}
}

func TestLogPick(t *testing.T) {
	t.Parallel()

	for _, answer := range []string{"2", "sandbar"} {
		got := sealeyetest.Run(t, newHarbor(), "log grey 3 --pick", sealeyetest.Answer("Which site?", answer))
		if got.Code != 0 || got.Stdout != "logged 3 grey seals at sandbar\n" {
			t.Errorf("%s: got %+v", answer, got)
		}
	}

	got := sealeyetest.Run(t, newHarbor(), "log grey 3 --pick")
	if got.Code != 2 || !strings.Contains(got.Stderr, "use --site") {
		t.Errorf("in a pipe: got %+v", got)
	}
}
