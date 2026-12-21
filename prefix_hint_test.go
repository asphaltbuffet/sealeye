package sealeye_test

import (
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

func TestHintsListNamesThatStartWithTheTypedOne(t *testing.T) {
	t.Parallel()

	type flags struct {
		Verbose, Verbatim, Secret, Dry bool
	}

	hidden := command("hidden", func(*sealeye.Binder, *struct{}) {})
	hidden.Hidden = true

	app := &sealeye.App{
		Name: "demo", Config: noFile(),
		Commands: sealeye.Commands{
			command("run", func(b *sealeye.Binder, in *flags) {
				b.Flag(&in.Verbose, "verbose", "", "")
				b.Flag(&in.Verbatim, "verbatim", "", "")
				b.Flag(&in.Secret, "verbosity-secret", "", "").Hidden()
				b.Flag(&in.Dry, "dry", "", "").Negatable()
			}),
			command("list", func(*sealeye.Binder, *struct{}) {}),
			command("listen", func(*sealeye.Binder, *struct{}) {}),
			command("lint", func(*sealeye.Binder, *struct{}) {}),
			command("lime", func(*sealeye.Binder, *struct{}) {}),
			hidden,
		},
	}

	for line, want := range map[string]string{
		"run --verb":      "unknown flag --verb (did you mean --verbose or --verbatim?)",
		"run --verbos":    "unknown flag --verbos (did you mean --verbose?)",
		"run --no-d":      "unknown flag --no-d (did you mean --no-dry?)",
		"run --verbosity": "unknown flag --verbosity",
		"li":              `unknown command "li" for "demo" (did you mean "lime", "lint" or "list"?)`,
		"hid":             `unknown command "hid" for "demo"`,
	} {
		_, err := app.Resolve(t.Context(), args(line))
		wantProblems(t, err, want)
	}
}
