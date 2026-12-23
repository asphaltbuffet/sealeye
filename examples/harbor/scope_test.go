package main

import (
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye/sealeyetest"
)

func TestScope(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, line     string
		code           int
		stdout, stderr string
	}{
		{name: "alone", line: "scope sandbar", stdout: "pointed the scope at sandbar\n"},
		{
			name: "with arguments for the scope", line: "scope kelp-point -- --zoom 8 --help",
			stdout: "pointed the scope at kelp-point with --zoom 8 --help\n",
		},
		{
			name: "a flag of its own", line: "scope sandbar --zoom 8", code: 2,
			stderr: "unknown flag --zoom (to pass it on, put it after --)",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := sealeyetest.Run(t, newHarbor(), test.line)
			if got.Code != test.code || got.Stdout != test.stdout || !strings.Contains(got.Stderr, test.stderr) {
				t.Errorf("got %+v", got)
			}
		})
	}
}
