package main

import (
	"testing"

	"github.com/asphaltbuffet/sealeye/sealeyetest"
)

func TestChartsListsTheChartsByDefault(t *testing.T) {
	t.Parallel()

	for _, line := range []string{"charts", "charts list"} {
		got := sealeyetest.Run(t, newHarbor(), line)

		want := "24 charts on board; chart 12 is out of date\n"
		if got.Code != 0 || got.Stdout != want || got.Stderr != "" {
			t.Errorf("%s: code %d, stderr %q, stdout %q", line, got.Code, got.Stderr, got.Stdout)
		}
	}
}

func TestChartsStillFetches(t *testing.T) {
	t.Parallel()

	got := sealeyetest.Run(t, newHarbor(), "charts fetch --speed 10")
	if got.Code != 0 || got.Stdout != "fetched 24 charts\n" {
		t.Errorf("code %d, stderr %q, stdout %q", got.Code, got.Stderr, got.Stdout)
	}
}
