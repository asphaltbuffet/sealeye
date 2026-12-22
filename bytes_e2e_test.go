package sealeye_test

import (
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

type sizeInput struct {
	Limit sealeye.Bytes
	Cap   *sealeye.Bytes
	Parts []sealeye.Bytes
	Cache sealeye.Bytes
}

func sizeApp() *sealeye.App {
	return oneCommand(func(b *sealeye.Binder, in *sizeInput) {
		in.Cache = 10_000_000
		b.Flag(&in.Limit, "limit", "", "largest file",
			sealeye.Range(sealeye.Bytes(1024), sealeye.Bytes(1_000_000_000))).Env("DEMO_LIMIT").Config("limit")
		b.Flag(&in.Cap, "cap", "", "cap")
		b.Flag(&in.Parts, "part", "", "parts").Config("parts")
		b.Flag(&in.Cache, "cache", "", "cache size", sealeye.Min(sealeye.Bytes(1000)))
		b.Form(sealeye.Arg(new(sealeye.Bytes), "size"))
	})
}

func sizeInvocation(env map[string]string, source sealeye.Source, args ...string) sealeye.Invocation {
	return sealeye.Invocation{Args: append([]string{"do"}, args...), Env: env, Source: source}
}

func TestBytesFromEverySource(t *testing.T) {
	t.Parallel()

	t.Run("command line", func(t *testing.T) {
		t.Parallel()

		v, err := sizeApp().Resolve(t.Context(),
			sizeInvocation(nil, nil, "--limit", "3KiB", "--cap=1.5GB", "--part", "1KB", "--part", "1KiB", "512B"))
		if err != nil {
			t.Fatal(err)
		}

		in := v.(sizeInput)
		if in.Limit != 3072 || in.Cap == nil || *in.Cap != 1_500_000_000 || len(in.Parts) != 2 || in.Parts[1] != 1024 {
			t.Errorf("got %+v", in)
		}

		if in.Cache != 10_000_000 {
			t.Errorf("default changed: %d", in.Cache)
		}
	})

	t.Run("environment and config", func(t *testing.T) {
		t.Parallel()

		v, err := sizeApp().Resolve(t.Context(),
			sizeInvocation(map[string]string{"DEMO_LIMIT": "2mib"}, mapSource{"parts": {"1KB", "2MB"}}, "5B"))
		if err != nil {
			t.Fatal(err)
		}

		in := v.(sizeInput)
		if in.Limit != 2<<20 || len(in.Parts) != 2 || in.Parts[1] != 2_000_000 {
			t.Errorf("got %+v", in)
		}
	})

	t.Run("bad sizes name the flag and the fix", func(t *testing.T) {
		t.Parallel()

		for args, want := range map[string]string{
			"--limit 10M":  `--limit "10M" is ambiguous: did you mean 10MB or 10MiB?`,
			"--limit 4096": `--limit 4096 needs a unit: did you mean 4096B?`,
			"--limit 1B":   `--limit "1B" must be between 1KiB and 1GB`,
			"--cache 5B":   `--cache "5B" must be at least 1KB`,
			"--limit -1B":  `--limit "-1B" must not be negative`,
		} {
			_, err := sizeApp().Resolve(t.Context(), sizeInvocation(nil, nil, append(strings.Fields(args), "1B")...))
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: got %v, want %q", args, err, want)
			}
		}
	})

	t.Run("environment errors name the variable", func(t *testing.T) {
		t.Parallel()

		_, err := sizeApp().Resolve(t.Context(), sizeInvocation(map[string]string{"DEMO_LIMIT": "10M"}, nil, "1B"))
		if err == nil || !strings.Contains(err.Error(), "did you mean 10MB or 10MiB?") {
			t.Errorf("got %v", err)
		}
	})
}

func TestHelpShowsSizes(t *testing.T) {
	t.Parallel()

	var text strings.Builder

	for _, page := range sizeApp().Pages() {
		for _, e := range page.Flags {
			text.WriteString(e.Name + "|" + e.Type + "|" + e.Default + "\n")
		}
	}

	for _, want := range []string{"limit|size|", "cap|size|", "part|sizes|", "cache|size|10MB"} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("missing %q in\n%s", want, text.String())
		}
	}
}
