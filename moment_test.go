package sealeye

import (
	"reflect"
	"testing"
	"time"
	_ "time/tzdata" // zones for the clock change test
)

func TestDurationUnits(t *testing.T) {
	t.Parallel()

	tests := map[string]time.Duration{
		"2w1d":       15 * 24 * time.Hour,
		"1d12h":      36 * time.Hour,
		"1w":         7 * 24 * time.Hour,
		"1.5d":       36 * time.Hour,
		"-2d":        -48 * time.Hour,
		"+1d":        24 * time.Hour,
		"1d30m15s":   24*time.Hour + 30*time.Minute + 15*time.Second,
		"1m30s":      90 * time.Second,
		"0":          0,
		"1d1ms":      24*time.Hour + time.Millisecond,
		"106751d23h": 106751*24*time.Hour + 23*time.Hour,
	}

	for text, want := range tests {
		t.Run(text, func(t *testing.T) {
			t.Parallel()

			var got time.Duration
			if err := setValue(reflect.ValueOf(&got).Elem(), []string{text}, conv{}); err != nil {
				t.Fatal(err)
			}

			if got != want {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

func TestDurationErrors(t *testing.T) {
	t.Parallel()

	const want = "is not a duration (try 30s, 5m, 2d or 1w)"

	for _, text := range []string{"5", "d", "1x", "1d2", "1w-1d", "9999999w", "106752d", "", "1d 2h"} {
		t.Run(text, func(t *testing.T) {
			t.Parallel()

			var got time.Duration

			err := setValue(reflect.ValueOf(&got).Elem(), []string{text}, conv{})
			if err == nil || err.Error() != want {
				t.Errorf("got %v, want %q", err, want)
			}
		})
	}
}

func TestFormatDuration(t *testing.T) {
	t.Parallel()

	tests := map[string]time.Duration{
		"0s":       0,
		"2w":       14 * 24 * time.Hour,
		"2w1d":     15 * 24 * time.Hour,
		"1d12h":    36 * time.Hour,
		"1h":       time.Hour,
		"1h30m":    90 * time.Minute,
		"10m":      10 * time.Minute,
		"1m30s":    90 * time.Second,
		"1.5s":     1500 * time.Millisecond,
		"100ms":    100 * time.Millisecond,
		"-2d":      -48 * time.Hour,
		"1w1d1h5s": 8*24*time.Hour + time.Hour + 5*time.Second,
	}

	for want, d := range tests {
		t.Run(want, func(t *testing.T) {
			t.Parallel()

			if got := formatDuration(d); got != want {
				t.Errorf("got %q, want %q", got, want)
			}

			var back time.Duration
			if err := setValue(reflect.ValueOf(&back).Elem(), []string{want}, conv{}); err != nil || back != d {
				t.Errorf("%q reads back as %v, %v", want, back, err)
			}
		})
	}
}

func newYork(t *testing.T) *time.Location {
	t.Helper()

	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}

	return loc
}

func parseTime(t *testing.T, text string, c conv) (time.Time, error) {
	t.Helper()

	var got time.Time

	err := setValue(reflect.ValueOf(&got).Elem(), []string{text}, c)

	return got, err
}

// friday is a Friday afternoon.
func friday(loc *time.Location) func() time.Time {
	return func() time.Time { return time.Date(2026, 12, 18, 15, 30, 45, 0, loc) }
}

func TestDates(t *testing.T) {
	t.Parallel()

	loc := newYork(t)
	c := conv{loc: loc, now: friday(loc)}

	tests := map[string]time.Time{
		"2026-12-20":                time.Date(2026, 12, 20, 0, 0, 0, 0, loc),
		"2026-12-20 15:04":          time.Date(2026, 12, 20, 15, 4, 0, 0, loc),
		"2026-12-20T15:04:05Z":      time.Date(2026, 12, 20, 15, 4, 5, 0, time.UTC),
		"2026-12-20T15:04:05+02:00": time.Date(2026, 12, 20, 13, 4, 5, 0, time.UTC),
	}

	for text, want := range tests {
		t.Run(text, func(t *testing.T) {
			t.Parallel()

			got, err := parseTime(t, text, c)
			if err != nil {
				t.Fatal(err)
			}

			if !got.Equal(want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

func TestDateErrors(t *testing.T) {
	t.Parallel()

	loc := newYork(t)

	tests := map[string]struct {
		cli  bool
		text string
		want string
	}{
		"junk": {true, "soon", "is not a date (try 2026-12-20, 2026-12-20 15:04 or yesterday)"},
		"junk off the cli": {
			false,
			"soon",
			"is not a date (try 2026-12-20, 2026-12-20 15:04 or 2026-12-20T15:04:05Z)",
		},
		"no such day": {
			false,
			"2026-02-30",
			"is not a date (try 2026-12-20, 2026-12-20 15:04 or 2026-12-20T15:04:05Z)",
		},
		"a weekday":           {true, "friday", "is not a date (try last friday or next friday)"},
		"a weekday in a mix":  {true, "Friday", "is not a date (try last friday or next friday)"},
		"relative in the env": {false, "yesterday", "is a relative date, which only the command line accepts"},
		"relative ago":        {false, "2h ago", "is a relative date, which only the command line accepts"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := parseTime(t, tt.text, conv{loc: loc, now: friday(loc), cli: tt.cli})
			if err == nil || err.Error() != tt.want {
				t.Errorf("got %v, want %q", err, tt.want)
			}
		})
	}
}

func TestRelativeDates(t *testing.T) {
	t.Parallel()

	loc := newYork(t)
	c := conv{loc: loc, now: friday(loc), cli: true}
	at := func(m time.Month, d, h, mins, s int) time.Time { return time.Date(2026, m, d, h, mins, s, 0, loc) }

	tests := map[string]time.Time{
		"now":            at(12, 18, 15, 30, 45),
		"today":          at(12, 18, 0, 0, 0),
		"yesterday":      at(12, 17, 0, 0, 0),
		"tomorrow":       at(12, 19, 0, 0, 0),
		"last friday":    at(12, 11, 0, 0, 0),
		"next friday":    at(12, 25, 0, 0, 0),
		"last thursday":  at(12, 17, 0, 0, 0),
		"next saturday":  at(12, 19, 0, 0, 0),
		"last saturday":  at(12, 12, 0, 0, 0),
		"next monday":    at(12, 21, 0, 0, 0),
		"3d ago":         at(12, 15, 0, 0, 0),
		"2w ago":         at(12, 4, 0, 0, 0),
		"1w2d ago":       at(12, 9, 0, 0, 0),
		"2h ago":         at(12, 18, 13, 30, 45),
		"1d12h ago":      at(12, 17, 3, 30, 45),
		"24h ago":        at(12, 17, 15, 30, 45),
		"90m ago":        at(12, 18, 14, 0, 45),
		"last-friday":    at(12, 11, 0, 0, 0),
		"3d-ago":         at(12, 15, 0, 0, 0),
		"LAST Friday":    at(12, 11, 0, 0, 0),
		"Yesterday":      at(12, 17, 0, 0, 0),
		" next  friday ": at(12, 25, 0, 0, 0),
	}

	for text, want := range tests {
		t.Run(text, func(t *testing.T) {
			t.Parallel()

			got, err := parseTime(t, text, c)
			if err != nil {
				t.Fatal(err)
			}

			if !got.Equal(want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

func TestRelativeDatesAcrossAClockChange(t *testing.T) {
	t.Parallel()

	loc := newYork(t)
	// The clocks went back on 2026-11-01, so that day has 25 hours.
	now := func() time.Time { return time.Date(2026, 11, 2, 10, 0, 0, 0, loc) }
	c := conv{loc: loc, now: now, cli: true}

	tests := map[string]time.Time{
		"yesterday": time.Date(2026, 11, 1, 0, 0, 0, 0, loc),
		"2d ago":    time.Date(2026, 10, 31, 0, 0, 0, 0, loc),
		"1w ago":    time.Date(2026, 10, 26, 0, 0, 0, 0, loc),
		"24h ago":   now().Add(-24 * time.Hour),
	}

	for text, want := range tests {
		got, err := parseTime(t, text, c)
		if err != nil || !got.Equal(want) {
			t.Errorf("%s: got %v, %v, want %v", text, got, err, want)
		}
	}
}

func TestFormatTime(t *testing.T) {
	t.Parallel()

	utc := time.UTC
	tests := map[string]struct {
		in   time.Time
		want string
	}{
		"midnight": {time.Date(2026, 12, 20, 0, 0, 0, 0, time.Local), "2026-12-20"},
		"minute":   {time.Date(2026, 12, 20, 15, 4, 0, 0, time.Local), "2026-12-20 15:04"},
		"seconds": {
			time.Date(2026, 12, 20, 15, 4, 5, 0, time.Local),
			"2026-12-20T15:04:05" + time.Date(2026, 12, 20, 15, 4, 5, 0, time.Local).Format("Z07:00"),
		},
		"another zone": {time.Date(2026, 12, 20, 0, 0, 0, 0, utc), "2026-12-20T00:00:00Z"},
		"fraction":     {time.Date(2026, 12, 20, 0, 0, 0, 5, utc), "2026-12-20T00:00:00.000000005Z"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := formatValue(reflect.ValueOf(tt.in))
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}

			back, err := parseTime(t, got, conv{})
			if err != nil || !back.Equal(tt.in) {
				t.Errorf("%q reads back as %v, %v", got, back, err)
			}
		})
	}
}

func TestRulesPrintDurationsAndDatesLikeHelp(t *testing.T) {
	t.Parallel()

	if err := Min(14 * 24 * time.Hour).check(time.Hour); err == nil || err.Error() != "must be at least 2w" {
		t.Errorf("got %v", err)
	}

	if err := Range(
		time.Hour,
		24*time.Hour,
	).check(48 * time.Hour); err == nil ||
		err.Error() != "must be between 1h and 1d" {
		t.Errorf("got %v", err)
	}

	day := time.Date(2026, 12, 20, 0, 0, 0, 0, time.Local)
	if got := OneOf(day).choices; len(got) != 1 || got[0] != "2026-12-20" {
		t.Errorf("got %v", got)
	}
}
