package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/asphaltbuffet/sealeye/sealeyetest"
)

func TestListPrintsATable(t *testing.T) {
	t.Parallel()

	got := sealeyetest.Run(t, newHarbor(), "list --species grey")

	want := `DATE        SITE        SPECIES  COUNT
2026-05-02  north-pier  grey     14
2026-05-03  kelp-point  grey     31
`
	if got.Code != 0 || got.Stdout != want || got.Stderr != "" {
		t.Errorf("got code %d, stderr %q, stdout\n%s", got.Code, got.Stderr, got.Stdout)
	}
}

func TestListLeavesOutTheHeader(t *testing.T) {
	t.Parallel()

	got := sealeyetest.Run(t, newHarbor(), "list --species grey --no-header")

	want := `2026-05-02  north-pier  grey  14
2026-05-03  kelp-point  grey  31
`
	if got.Code != 0 || got.Stdout != want || got.Stderr != "" {
		t.Errorf("got code %d, stderr %q, stdout\n%s", got.Code, got.Stderr, got.Stdout)
	}
}

func TestListPrintsJSON(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"list --species ringed --json": `{"sightings":[{"date":"2026-05-03","site":"sandbar","species":"ringed","count":3}]}`,
		"list --min 1000 --json":       `{"sightings":[]}`,
	}

	for line, want := range tests {
		got := sealeyetest.Run(t, newHarbor(), line)
		if compact := strings.Join(strings.Fields(got.Stdout), ""); got.Code != 0 || compact != want {
			t.Errorf("%s: code %d, got %s", line, got.Code, got.Stdout)
		}
	}
}

func TestListSaysWhenNothingMatches(t *testing.T) {
	t.Parallel()

	got := sealeyetest.Run(t, newHarbor(), "list --min 1000")
	if got.Code != 0 || got.Stdout != "" || got.Stderr != "no sightings match\n" {
		t.Errorf("got %+v", got)
	}
}

func TestListFilters(t *testing.T) {
	t.Parallel()

	got := sealeyetest.Run(t, newHarbor(), "list --site sandbar --site fog-rock --min 5")

	result, ok := got.Value.(sightingList)
	if !ok || len(result.Sightings) == 0 {
		t.Fatalf("got %+v", got)
	}

	for _, s := range result.Sightings {
		if !slices.Contains([]string{"sandbar", "fog-rock"}, s.Site) || s.Count < 5 {
			t.Errorf("%+v doesn't match the filters", s)
		}
	}
}

// The command line wins over the environment, which wins over the config file.
func TestListSpeciesSources(t *testing.T) {
	t.Parallel()

	env, config := sealeyetest.Env("HARBOR_SPECIES", "harbor"), sealeyetest.Config("list.species", "ringed")

	tests := []struct {
		line string
		opts []sealeyetest.Option
		want string
	}{
		{"list", nil, ""},
		{"list", []sealeyetest.Option{config}, "ringed"},
		{"list", []sealeyetest.Option{config, env}, "harbor"},
		{"list --species grey", []sealeyetest.Option{config, env}, "grey"},
	}

	for _, test := range tests {
		in, err := sealeyetest.Parse[listInput](t, newHarbor(), test.line, test.opts...)
		if err != nil || in.Species != test.want {
			t.Errorf("%s: got %q, %v, want %q", test.line, in.Species, err, test.want)
		}
	}
}

func TestListRejectsWhatItDoesNotKnow(t *testing.T) {
	t.Parallel()

	for _, line := range []string{"list --species walrus", "list --site atlantis", "list --min 0"} {
		if got := sealeyetest.Run(t, newHarbor(), line); got.Code != 2 || !strings.Contains(got.Stderr, "must be") {
			t.Errorf("%s: got %+v", line, got)
		}
	}
}

func TestConfigFile(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	path := filepath.Join(home, ".harbor.toml")
	homeEnv := sealeyetest.Env("HOME", home)

	// Having no config file is fine.
	in, err := sealeyetest.Parse[listInput](t, newHarbor(), "list", homeEnv, sealeyetest.UseConfig())
	if err != nil || in.Species != "" {
		t.Errorf("without a file: got %+v, %v", in, err)
	}

	// Naming one that doesn't exist isn't.
	_, err = sealeyetest.Parse[listInput](t, newHarbor(), "list --config-file "+sealeyetest.Quote(path))
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("with a missing file: got %v", err)
	}

	if err = os.WriteFile(path, []byte("[list]\nspecies = \"grey\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	in, err = sealeyetest.Parse[listInput](t, newHarbor(), "list", homeEnv, sealeyetest.UseConfig())
	if err != nil || in.Species != "grey" {
		t.Errorf("with a file: got %+v, %v", in, err)
	}
}

func TestListColours(t *testing.T) {
	t.Parallel()

	got := sealeyetest.Run(t, newHarbor(), "list --species ringed", sealeyetest.Marked())

	want := "«heading:DATE»        «heading:SITE»     «heading:SPECIES»  «heading:COUNT»\n" +
		"«muted:2026-05-03»  «name:sandbar»  ringed   3\n"
	if got.Stdout != want {
		t.Errorf("got\n%s\nwant\n%s", got.Stdout, want)
	}
}

func TestListDate(t *testing.T) {
	t.Parallel()

	got := sealeyetest.Run(t, newHarbor(), "list --date 2026-05-03")
	if got.Code != 0 || strings.Count(got.Stdout, "\n2026-05-03  ") != 2 || strings.Contains(got.Stdout, "2026-05-02") {
		t.Errorf("got code %d, stdout\n%s", got.Code, got.Stdout)
	}
}

func TestListSuggestsDates(t *testing.T) {
	t.Parallel()

	for line, want := range map[string][]string{
		"list --date 2026-05-0":         {"2026-05-02", "2026-05-03", "2026-05-04"},
		"list --site sandbar --date ":   {"2026-05-02", "2026-05-03"},
		"list --site atlantis --date 2": nil,
	} {
		if got := sealeyetest.Complete(t, newHarbor(), line); !slices.Equal(got.Values, want) {
			t.Errorf("%s: got %q, want %q", line, got.Values, want)
		}
	}
}

func TestDaysAtDescribesDays(t *testing.T) {
	t.Parallel()

	got := daysAt([]string{"sandbar"})
	if len(got) == 0 || got[0].Help == "" {
		t.Errorf("got %v, want days that say how many sightings they have", got)
	}
}

func TestListSince(t *testing.T) {
	t.Parallel()

	utc := time.UTC
	now := sealeyetest.Now(time.Date(2026, 5, 5, 9, 0, 0, 0, utc))

	for line, want := range map[string]int{
		"list --since 2026-05-03":    3,
		"list --since yesterday":     1,
		"list --since '3d ago'":      5,
		"list --since 'last sunday'": 3,
	} {
		got := sealeyetest.Run(t, newHarbor(), line, now, sealeyetest.Location(utc))

		if got.Code != 0 || strings.Count(got.Stdout, "\n2026-05-") != want {
			t.Errorf("%s: code %d, stdout\n%s", line, got.Code, got.Stdout)
		}
	}
}
