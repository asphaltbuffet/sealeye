package sealeye_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/sealeyetest"
)

func shown(name, short string, hidden bool) sealeye.CommandOrGroup {
	return &sealeye.Command[sealeye.None, sealeye.None]{Name: name, Short: short, Hidden: hidden, Run: runNone}
}

func sectionApp() *sealeye.App {
	return appOf(
		sealeye.Section("Lending", shown("lend", "lend a book", false), shown("borrow", "borrow a book", false)),
		sealeye.Section("Upkeep", shown("check", "check the shelves", false)),
		sealeye.Section("Secret", shown("ghost", "", true)),
		shown("init", "set up", false),
	)
}

func TestHelpListsSectionsInOrder(t *testing.T) {
	t.Parallel()

	out := invoke(t, sectionApp(), args("--help")).stdout

	want := []string{"Lending:", "borrow", "lend", "Upkeep:", "check", "Available Commands:", "init"}
	last := -1

	for _, w := range want {
		i := strings.Index(out, w)
		if i <= last {
			t.Fatalf("%q out of place in:\n%s", w, out)
		}

		last = i
	}

	if strings.Contains(out, "Secret") {
		t.Errorf("section of hidden commands shown:\n%s", out)
	}
}

func TestSectionDoesNotChangeRouting(t *testing.T) {
	t.Parallel()

	if got := invoke(t, sectionApp(), args("lend")); got.Code != 0 {
		t.Errorf("code %d, stderr %q", got.Code, got.stderr)
	}

	got := invoke(t, sectionApp(), args("lnd"))
	if got.Code == 0 || !strings.Contains(got.stderr, "lend") {
		t.Errorf("no hint: code %d, stderr %q", got.Code, got.stderr)
	}
}

func TestSectionsInAGroup(t *testing.T) {
	t.Parallel()

	app := appOf(&sealeye.Group{Name: "shelf", Commands: sealeye.Commands{
		sealeye.Section("Lending", shown("lend", "lend a book", false)),
	}})

	if out := invoke(t, app, args("shelf --help")).stdout; !strings.Contains(out, "Lending:\n  lend") {
		t.Errorf("section missing:\n%s", out)
	}

	if got := invoke(t, app, args("shelf lend")); got.Code != 0 {
		t.Errorf("code %d, stderr %q", got.Code, got.stderr)
	}
}

func TestHelpDataCarriesSections(t *testing.T) {
	t.Parallel()

	top := sectionApp().Pages()[0]

	if len(top.Sections) != 2 || top.Sections[0].Title != "Lending" || top.Sections[1].Title != "Upkeep" {
		t.Fatalf("Sections = %+v", top.Sections)
	}

	if names := top.Sections[0].Commands; len(names) != 2 || names[0].Name != "borrow" || names[1].Name != "lend" {
		t.Errorf("Lending = %+v", names)
	}

	for _, e := range top.Commands {
		if e.Name == "lend" || e.Name == "check" {
			t.Errorf("%s listed outside its section", e.Name)
		}
	}
}

func TestManPageShowsSections(t *testing.T) {
	t.Parallel()

	if out := invoke(t, sectionApp(), args("man")).stdout; !strings.Contains(out, "Lending") {
		t.Errorf("man page lacks the section:\n%s", out)
	}
}

func TestCheckReportsSectionMistakes(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		app  *sealeye.App
		want string
	}{
		"no title": {
			appOf(sealeye.Section("", named("a"))),
			"demo: section has no title",
		},
		"nested": {
			appOf(sealeye.Section("Outer", sealeye.Section("Inner", named("a")))),
			`demo: section "Inner" is inside section "Outer"`,
		},
		"in a group": {
			appOf(&sealeye.Group{Name: "g", Commands: sealeye.Commands{sealeye.Section("", named("a"))}}),
			"demo g: section has no title",
		},
		"name clash across sections": {
			appOf(sealeye.Section("One", named("a")), sealeye.Section("Two", named("a"))),
			`demo: "a" names both a and a`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			errs := tt.app.Check()
			if len(errs) != 1 || errs[0].Error() != tt.want {
				t.Errorf("got %v, want %s", errs, tt.want)
			}
		})
	}
}

func TestCompletionOffersCommandsInSections(t *testing.T) {
	t.Parallel()

	got := sealeyetest.Complete(t, sectionApp(), "").Values

	for _, want := range []string{"lend", "borrow", "check", "init"} {
		if !slices.Contains(got, want) {
			t.Errorf("%q not offered in %v", want, got)
		}
	}
}
