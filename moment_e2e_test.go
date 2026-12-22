package sealeye_test

import (
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // the zone below

	"github.com/asphaltbuffet/sealeye"
)

type momentInput struct {
	Since  time.Time
	Until  *time.Time
	Marks  []time.Time
	Every  time.Duration
	Target time.Time
}

func momentApp() *sealeye.App {
	return oneCommand(func(b *sealeye.Binder, in *momentInput) {
		in.Every = 14 * 24 * time.Hour
		in.Target = time.Date(2026, 12, 20, 0, 0, 0, 0, time.Local)
		b.Flag(&in.Since, "since", "", "start").Env("DEMO_SINCE").Config("since")
		b.Flag(&in.Until, "until", "", "end")
		b.Flag(&in.Marks, "mark", "", "marks").Config("marks")
		b.Flag(&in.Every, "every", "", "interval").Env("DEMO_EVERY").Config("every")
		b.Flag(&in.Target, "target", "", "target")
		b.Form(sealeye.Arg(new(time.Time), "when"))
	})
}

func momentInvocation(t *testing.T, env map[string]string, source sealeye.Source, args ...string) sealeye.Invocation {
	t.Helper()

	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}

	return sealeye.Invocation{
		Args: append([]string{"do"}, args...), Env: env, Source: source, Location: loc,
		Now: func() time.Time { return time.Date(2026, 12, 18, 15, 30, 0, 0, loc) },
	}
}

func TestMomentsFromEverySource(t *testing.T) {
	t.Parallel()

	berlin := func(m time.Month, d, h int) time.Time {
		loc, _ := time.LoadLocation("Europe/Berlin")

		return time.Date(2026, m, d, h, 0, 0, 0, loc)
	}

	t.Run("command line", func(t *testing.T) {
		t.Parallel()

		inv := momentInvocation(t, nil, nil, "--since", "yesterday", "--until=2026-12-20", "--mark", "last friday",
			"--mark", "2026-12-01 09:00", "--every", "1d12h", "2026-12-24")

		v, err := momentApp().Resolve(t.Context(), inv)
		if err != nil {
			t.Fatal(err)
		}

		in := v.(momentInput)
		if !in.Since.Equal(berlin(12, 17, 0)) || !in.Until.Equal(berlin(12, 20, 0)) {
			t.Errorf("since %v, until %v", in.Since, in.Until)
		}

		if len(in.Marks) != 2 || !in.Marks[0].Equal(berlin(12, 11, 0)) || !in.Marks[1].Equal(berlin(12, 1, 9)) {
			t.Errorf("marks %v", in.Marks)
		}

		if in.Every != 36*time.Hour {
			t.Errorf("every %v", in.Every)
		}
	})

	t.Run("environment and config", func(t *testing.T) {
		t.Parallel()

		inv := momentInvocation(t, map[string]string{"DEMO_SINCE": "2026-12-01", "DEMO_EVERY": "2w1d"},
			mapSource{"marks": {"2026-12-02", "2026-12-03 10:00"}}, "2026-12-24")

		v, err := momentApp().Resolve(t.Context(), inv)
		if err != nil {
			t.Fatal(err)
		}

		in := v.(momentInput)
		if !in.Since.Equal(berlin(12, 1, 0)) || in.Every != 15*24*time.Hour || len(in.Marks) != 2 {
			t.Errorf("got %+v", in)
		}
	})

	t.Run("relative dates only on the command line", func(t *testing.T) {
		t.Parallel()

		for name, inv := range map[string]sealeye.Invocation{
			"environment": momentInvocation(t, map[string]string{"DEMO_SINCE": "yesterday"}, nil, "2026-12-24"),
			"config":      momentInvocation(t, nil, mapSource{"marks": {"2h ago"}}, "2026-12-24"),
		} {
			_, err := momentApp().Resolve(t.Context(), inv)
			if err == nil || !strings.Contains(err.Error(), "is a relative date, which only the command line accepts") {
				t.Errorf("%s: got %v", name, err)
			}
		}
	})

	t.Run("a bad date", func(t *testing.T) {
		t.Parallel()

		_, err := momentApp().Resolve(t.Context(), momentInvocation(t, nil, nil, "--since", "friday", "2026-12-24"))
		if err == nil ||
			!strings.Contains(err.Error(), `--since "friday" is not a date (try last friday or next friday)`) {
			t.Errorf("got %v", err)
		}
	})
}

func TestHelpShowsDatesAndDurations(t *testing.T) {
	t.Parallel()

	pages := momentApp().Pages()
	var text strings.Builder

	for _, page := range pages {
		for _, e := range page.Flags {
			text.WriteString(e.Name + "|" + e.Type + "|" + e.Default + "\n")
		}
	}

	for _, want := range []string{"since|date|", "until|date|", "mark|dates|", "every|duration|2w", "target|date|2026-12-20"} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("missing %q in\n%s", want, text.String())
		}
	}
}
