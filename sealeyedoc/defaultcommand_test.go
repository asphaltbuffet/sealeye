package sealeyedoc_test

import (
	"context"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/sealeyedoc"
)

func appWithDefault() *sealeye.App {
	run := func(context.Context, *sealeye.IO, none) (none, error) { return none{}, nil }

	return &sealeye.App{Name: "demo", Commands: sealeye.Commands{&sealeye.Group{
		Name: "charts", Default: "list",
		Commands: sealeye.Commands{
			&sealeye.Command[none, none]{Name: "list", Short: "list the charts", Run: run},
			&sealeye.Command[none, none]{Name: "fetch", Short: "fetch the charts", Run: run},
		},
	}}}
}

func TestDescribeMarksTheDefault(t *testing.T) {
	t.Parallel()

	for _, c := range sealeyedoc.Describe(appWithDefault()).Commands {
		if c.Path != "demo charts" {
			continue
		}

		for _, e := range c.Commands {
			if e.IsDefault != (e.Name == "list") {
				t.Errorf("%s: IsDefault is %v", e.Name, e.IsDefault)
			}
		}

		return
	}

	t.Fatal("no page for the group")
}

func TestEveryFormatShowsTheDefault(t *testing.T) {
	t.Parallel()

	app := appWithDefault()

	json, err := sealeyedoc.JSON(app)
	if err != nil {
		t.Fatal(err)
	}

	yaml, err := sealeyedoc.YAML(app)
	if err != nil {
		t.Fatal(err)
	}

	for name, got := range map[string]string{
		"json":     string(json),
		"yaml":     string(yaml),
		"markdown": string(sealeyedoc.Markdown(app)["demo_charts.md"]),
		"rest":     string(sealeyedoc.ReST(app)["demo_charts.rst"]),
	} {
		if got == "" {
			t.Errorf("%s: no page", name)

			continue
		}

		if n := strings.Count(got, "default_command") + strings.Count(got, "(default)"); n != 1 {
			t.Errorf("%s marks the default %d times:\n%s", name, n, got)
		}
	}
}
