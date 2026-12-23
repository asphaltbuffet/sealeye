package sealeye

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// conv is what turning text into a value may depend on.
type conv struct {
	now func() time.Time // the run's one "now"; nil means the clock
	loc *time.Location   // local time; nil means [time.Local]
	cli bool             // the text was typed on the command line

	files Files // what path rules look at; nil means they accept everything
}

const (
	day  = 24 * time.Hour
	week = 7 * day

	durationHint = "is not a duration (try 30s, 5m, 2d or 1w)"
)

var errDuration = errors.New(durationHint)

// parseDuration reads what [time.ParseDuration] reads, and also days (d, 24
// hours) and weeks (w, 7 days) in any combination with the other units.
func parseDuration(text string) (time.Duration, error) {
	if !strings.ContainsAny(text, "dw") {
		d, err := time.ParseDuration(text)
		if err != nil {
			return 0, errDuration
		}

		return d, nil
	}

	rest, negative := text, false

	switch {
	case strings.HasPrefix(rest, "-"):
		rest, negative = rest[1:], true
	case strings.HasPrefix(rest, "+"):
		rest = rest[1:]
	}

	var total uint64

	for rest != "" {
		end := strings.IndexFunc(rest, func(r rune) bool { return r != '.' && (r < '0' || r > '9') })
		if end <= 0 {
			return 0, errDuration
		}

		unit := rest[end:]

		stop := strings.IndexFunc(unit, func(r rune) bool { return r == '.' || r >= '0' && r <= '9' })
		if stop < 0 {
			stop = len(unit)
		}

		piece, err := unitDuration(rest[:end], unit[:stop])
		if err != nil {
			return 0, err
		}

		total += uint64(piece) //nolint:gosec // piece is not negative

		if total > math.MaxInt64+1 {
			return 0, errDuration
		}

		rest = unit[stop:]
	}

	if negative {
		return time.Duration(-total), nil //nolint:gosec // total is at most 1<<63
	}

	if total > math.MaxInt64 {
		return 0, errDuration
	}

	return time.Duration(total), nil
}

// unitDuration is one number and its unit, without a sign.
func unitDuration(number, unit string) (time.Duration, error) {
	scale := int64(1)

	switch unit {
	case "d":
		scale, unit = int64(day/time.Hour), "h"
	case "w":
		scale, unit = int64(week/time.Hour), "h"
	}

	d, err := time.ParseDuration(number + unit)
	if err != nil || d < 0 || int64(d) > math.MaxInt64/scale {
		return 0, errDuration
	}

	return time.Duration(int64(d) * scale), nil
}

// formatDuration writes d in a form that [parseDuration] reads: weeks and days,
// then the rest, without zero parts, as in "2w1d" or "1d12h".
func formatDuration(d time.Duration) string {
	if d == math.MinInt64 {
		return d.String()
	}

	if d < 0 {
		return "-" + formatDuration(-d)
	}

	var b strings.Builder

	if w := int64(d / week); w > 0 {
		b.WriteString(strconv.FormatInt(w, 10) + "w")

		d -= time.Duration(w * int64(week))
	}

	if n := int64(d / day); n > 0 {
		b.WriteString(strconv.FormatInt(n, 10) + "d")

		d -= time.Duration(n * int64(day))
	}

	if d > 0 || b.Len() == 0 {
		s := d.String()
		if strings.HasSuffix(s, "m0s") {
			s = s[:len(s)-2]
		}

		s = strings.Replace(s, "h0m", "h", 1)

		b.WriteString(s)
	}

	return b.String()
}

const (
	dateOnly    = "2006-01-02"
	dateMinutes = "2006-01-02 15:04"

	dateHint     = "is not a date (try 2026-12-20, 2026-12-20 15:04 or 2026-12-20T15:04:05Z)"
	dateHintCLI  = "is not a date (try 2026-12-20, 2026-12-20 15:04 or yesterday)"
	weekdayHint  = "is not a date (try last %[1]s or next %[1]s)"
	relativeOnly = "is a relative date, which only the command line accepts"
)

// readTime reads a date: 2026-12-20, 2026-12-20 15:04 or RFC 3339. On the
// command line it also reads relative dates such as "yesterday" or "2h ago".
func readTime(text string, c conv) (time.Time, error) {
	loc := c.loc
	if loc == nil {
		loc = time.Local
	}

	for _, layout := range []string{dateOnly, dateMinutes} {
		if t, err := time.ParseInLocation(layout, text, loc); err == nil {
			return t, nil
		}
	}

	if t, err := time.Parse(time.RFC3339, text); err == nil {
		return t, nil
	}

	words := relativeWords(text)

	if weekday, ok := weekdays[strings.Join(words, " ")]; ok && c.cli {
		return time.Time{}, fmt.Errorf(weekdayHint, strings.ToLower(weekday.String()))
	}

	t, ok := relativeTime(words, c.clock().In(loc), loc)

	switch {
	case ok && c.cli:
		return t, nil
	case ok:
		return time.Time{}, errors.New(relativeOnly)
	case c.cli:
		return time.Time{}, errors.New(dateHintCLI)
	default:
		return time.Time{}, errors.New(dateHint)
	}
}

// clock is the run's "now".
func (c conv) clock() time.Time {
	if c.now == nil {
		return time.Now()
	}

	return c.now()
}

var weekdays = func() map[string]time.Weekday {
	days := map[string]time.Weekday{}
	for d := time.Sunday; d <= time.Saturday; d++ {
		days[strings.ToLower(d.String())] = d
	}

	return days
}()

// relativeWords splits a relative date into lower-case words. A hyphen counts
// as a space. Text that starts with a sign is never relative.
func relativeWords(text string) []string {
	if strings.HasPrefix(text, "-") || strings.HasPrefix(text, "+") {
		return nil
	}

	return strings.Fields(strings.ToLower(strings.ReplaceAll(text, "-", " ")))
}

const (
	last = "last"
	next = "next"

	daysInWeek = 7
)

// relativeTime resolves words against now. Days are whole calendar days in loc,
// so a clock change doesn't move the result.
func relativeTime(words []string, now time.Time, loc *time.Location) (time.Time, bool) {
	y, m, d := now.Date()
	startOf := func(offset int) time.Time { return time.Date(y, m, d+offset, 0, 0, 0, 0, loc) }

	switch {
	case len(words) == 1:
		offsets := map[string]int{"today": 0, "yesterday": -1, "tomorrow": 1}
		if offset, ok := offsets[words[0]]; ok {
			return startOf(offset), true
		}

		return now, words[0] == "now"
	case len(words) == 2 && (words[0] == last || words[0] == next):
		target, ok := weekdays[words[1]]
		if !ok {
			return time.Time{}, false
		}

		return startOf(weekdayOffset(words[0] == next, now.Weekday(), target)), true
	case len(words) >= 2 && words[len(words)-1] == "ago":
		return timeAgo(strings.Join(words[:len(words)-1], ""), now, startOf)
	default:
		return time.Time{}, false
	}
}

// weekdayOffset is how many days from today the last or next weekday is. When
// today is that weekday, it is a week away.
func weekdayOffset(forward bool, today, target time.Weekday) int {
	ahead := (int(target) - int(today) + daysInWeek) % daysInWeek
	if !forward {
		ahead = -(int(today) - int(target) + daysInWeek) % daysInWeek
	}

	switch {
	case ahead != 0:
		return ahead
	case forward:
		return daysInWeek
	default:
		return -daysInWeek
	}
}

// timeAgo is a duration back from now. Whole days and weeks go back by the
// calendar to the start of a day; anything else goes back by the clock.
func timeAgo(text string, now time.Time, startOf func(offset int) time.Time) (time.Time, bool) {
	ago, err := parseDuration(text)
	if err != nil || ago < 0 {
		return time.Time{}, false
	}

	if wholeDays(text) && ago%day == 0 {
		return startOf(-int(ago / day)), true
	}

	return now.Add(-ago), true
}

// wholeDays reports whether a duration text counts in days and weeks only.
func wholeDays(text string) bool {
	units := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r == '.' {
			return -1
		}

		return r
	}, text)

	return units != "" && strings.Trim(units, "dw") == ""
}

// formatTime writes t in the shortest form that [readTime] reads back to the same
// moment, taking "local" to mean [time.Local].
func formatTime(t time.Time) string {
	if t.Location() == time.Local {
		switch h, m, s := t.Clock(); {
		case h == 0 && m == 0 && s == 0 && t.Nanosecond() == 0:
			return t.Format(dateOnly)
		case s == 0 && t.Nanosecond() == 0:
			return t.Format(dateMinutes)
		}
	}

	return t.Format(time.RFC3339Nano)
}
