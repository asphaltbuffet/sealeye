package main

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/sealeyetest"
)

// Inside [synctest.Test] the clock is fake: the survey takes its usual seven
// seconds, and the test takes none.
func TestSurvey(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		got := sealeyetest.Run(t, newHarbor(), "survey")

		wantOut := `✓ north-pier  14 seals
✓ sandbar     25 seals
✓ kelp-point  31 seals
✗ fog-rock    too foggy to count
warning: kelp-point is crowded: 31 seals on the haul-out
`
		wantErr := `north-pier
sandbar
north-pier: done (14 seals)
kelp-point
sandbar: done (25 seals)
fog-rock
fog-rock: failed (too foggy to count)
kelp-point: done (31 seals)
harbor: 1 of 4 sites failed
`
		if got.Code != 1 || got.Stdout != wantOut || got.Stderr != wantErr {
			t.Errorf("code %d\nstdout:\n%s\nstderr:\n%s", got.Code, got.Stdout, got.Stderr)
		}

		if took := time.Since(start); took != 6900*time.Millisecond {
			t.Errorf("took %v", took)
		}
	})
}

func TestSurveyOneBoatVisitsOneSiteAtATime(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		got := sealeyetest.Run(t, newHarbor(), "survey --boats 1")
		if !strings.HasPrefix(got.Stderr, "north-pier\nnorth-pier: done (14 seals)\nsandbar\nsandbar: done") {
			t.Errorf("got %s", got.Stderr)
		}
	})
}

func TestSpeed(t *testing.T) {
	t.Parallel()

	tests := map[string]time.Duration{
		"survey --speed 0.5":       13800 * time.Millisecond,
		"survey --speed 10":        690 * time.Millisecond,
		"charts fetch":             5100 * time.Millisecond,
		"charts fetch --speed 0.5": 10200 * time.Millisecond,
	}

	for line, want := range tests {
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			sealeyetest.Run(t, newHarbor(), line)

			if took := time.Since(start); took != want {
				t.Errorf("%s took %v, want %v", line, took, want)
			}
		})
	}

	for _, line := range []string{"survey --speed 0", "charts fetch --speed -1", "survey --speed 11"} {
		if got := sealeyetest.Run(t, newHarbor(), line); got.Code != 2 {
			t.Errorf("%s: got %+v", line, got)
		}
	}
}

func TestFetchCharts(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		got := sealeyetest.Run(t, newHarbor(), "charts fetch")

		wantErr := `Fetching charts
warning: chart 12 is out of date
Fetching charts: done
`
		if got.Code != 0 || got.Stdout != "fetched 24 charts\n" || got.Stderr != wantErr {
			t.Errorf("got %+v", got)
		}
	})
}

func TestCtrlCStopsTheWork(t *testing.T) {
	t.Parallel()

	for _, line := range []string{"survey", "charts fetch"} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			time.AfterFunc(time.Second, cancel)

			var out, progress strings.Builder

			start := time.Now()
			got := newHarbor().Invoke(ctx, sealeye.Invocation{
				Args: strings.Fields(line), Stdout: &out, Stderr: &progress,
			})

			if got.Code != 130 || out.String() != "" || time.Since(start) != time.Second {
				t.Errorf("%s: got %+v after %v, stdout %q", line, got, time.Since(start), out.String())
			}

			if strings.Contains(progress.String(), "context canceled") {
				t.Errorf("%s: got %s", line, progress.String())
			}
		})
	}
}

// Marked shows styles as marks instead of escape codes.
func TestSurveyColours(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		got := sealeyetest.Run(t, newHarbor(), "survey", sealeyetest.Marked())
		for _, want := range []string{
			"«good:✓» north-pier  «good:14 seals»\n",
			"«error:✗» fog-rock    «error:too foggy to count»\n",
		} {
			if !strings.Contains(got.Stdout, want) {
				t.Errorf("%q is missing from:\n%s", want, got.Stdout)
			}
		}
	})
}

func TestSurveyWarningsAreInTheJSON(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		got := sealeyetest.Run(t, newHarbor(), "survey --json")
		want := `"warnings": [
    "kelp-point is crowded: 31 seals on the haul-out"
  ]`
		if !strings.Contains(got.Stdout, want) {
			t.Errorf("stdout:\n%s", got.Stdout)
		}
	})
}
