package main

import (
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/sealeyetest"
)

func TestListReadsTheSharedLogbook(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		line string
		opts []sealeyetest.Option
		want string
	}{
		{line: "list", want: "harbor.log"},
		{line: "--logbook seals.log list", want: "seals.log"},
		{line: "list --logbook seals.log", want: "seals.log"},
		{line: "list", opts: []sealeyetest.Option{sealeyetest.Env("HARBOR_LOGBOOK", "env.log")}, want: "env.log"},
		{line: "list", opts: []sealeyetest.Option{sealeyetest.Config("logbook", "config.log")}, want: "config.log"},
	} {
		in, err := sealeyetest.Parse[listInput](t, newHarbor(), tt.line, tt.opts...)
		if err != nil {
			t.Fatalf("%q: %v", tt.line, err)
		}

		if in.File != sealeye.File(tt.want) {
			t.Errorf("%q: logbook %q, want %q", tt.line, in.File, tt.want)
		}
	}
}

func TestLogSharesTheLogbook(t *testing.T) {
	t.Parallel()

	in, err := sealeyetest.Parse[logInput](t, newHarbor(), "--logbook seals.log log grey 1")
	if err != nil {
		t.Fatal(err)
	}

	if in.File != "seals.log" || in.Species != "grey" {
		t.Errorf("got %+v", in)
	}
}

func TestSurveyHasNoLogbook(t *testing.T) {
	t.Parallel()

	got := sealeyetest.Run(t, newHarbor(), "--logbook seals.log survey")
	if got.Code != 2 || !strings.Contains(got.Stderr, "unknown flag --logbook") {
		t.Errorf("got code %d, stderr %q", got.Code, got.Stderr)
	}
}
