package sealeye_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

type mapInput struct {
	Labels map[string]string
	Limits map[string]int
	Base   map[string]string
}

var mapDefault = map[string]string{"zone": "a", "env": "dev"}

func mapApp() *sealeye.App {
	return oneCommand(func(b *sealeye.Binder, in *mapInput) {
		in.Base = mapDefault
		b.Flag(&in.Labels, "label", "", "label to set").Env("DEMO_LABELS").Config("labels")
		b.Flag(&in.Limits, "limit", "", "limit to set")
		b.Flag(&in.Base, "base", "", "base labels")
	})
}

func resolveMap(t *testing.T, env map[string]string, source sealeye.Source, args ...string) (mapInput, error) {
	t.Helper()

	v, err := mapApp().Resolve(t.Context(), sealeye.Invocation{Args: append([]string{"do"}, args...), Env: env, Source: source})
	if err != nil {
		return mapInput{}, err
	}

	return v.(mapInput), nil
}

func TestMapFlag(t *testing.T) {
	t.Parallel()

	t.Run("each use adds an entry", func(t *testing.T) {
		t.Parallel()

		in, err := resolveMap(t, nil, nil, "--label", "env=prod", "--label=tier=web", "--limit", "cpu=4")
		if err != nil {
			t.Fatal(err)
		}

		if want := map[string]string{"env": "prod", "tier": "web"}; !reflect.DeepEqual(in.Labels, want) {
			t.Errorf("labels: got %v", in.Labels)
		}

		if want := map[string]int{"cpu": 4}; !reflect.DeepEqual(in.Limits, want) {
			t.Errorf("limits: got %v", in.Limits)
		}
	})

	t.Run("a value may contain =", func(t *testing.T) {
		t.Parallel()

		in, err := resolveMap(t, nil, nil, "--label", "q=a=b", "--label", "empty=")
		if err != nil || in.Labels["q"] != "a=b" || in.Labels["empty"] != "" || len(in.Labels) != 2 {
			t.Errorf("got %v, %v", in.Labels, err)
		}
	})

	t.Run("the first use replaces the default, which is never written to", func(t *testing.T) {
		t.Parallel()

		in, err := resolveMap(t, nil, nil, "--base", "env=prod", "--base", "tier=web")
		if err != nil {
			t.Fatal(err)
		}

		if want := map[string]string{"env": "prod", "tier": "web"}; !reflect.DeepEqual(in.Base, want) {
			t.Errorf("got %v", in.Base)
		}

		if want := map[string]string{"zone": "a", "env": "dev"}; !reflect.DeepEqual(mapDefault, want) {
			t.Errorf("default changed: %v", mapDefault)
		}

		in, err = resolveMap(t, nil, nil)
		if err != nil || !reflect.DeepEqual(in.Base, mapDefault) {
			t.Errorf("unused: got %v, %v", in.Base, err)
		}
	})

	t.Run("environment is split at commas", func(t *testing.T) {
		t.Parallel()

		in, err := resolveMap(t, map[string]string{"DEMO_LABELS": "env=prod,tier=web"}, nil)
		if err != nil || len(in.Labels) != 2 || in.Labels["tier"] != "web" {
			t.Errorf("got %v, %v", in.Labels, err)
		}
	})

	t.Run("the command line is not split", func(t *testing.T) {
		t.Parallel()

		in, err := resolveMap(t, nil, nil, "--label", "env=a,b")
		if err != nil || in.Labels["env"] != "a,b" || len(in.Labels) != 1 {
			t.Errorf("got %v, %v", in.Labels, err)
		}
	})

	t.Run("config entries", func(t *testing.T) {
		t.Parallel()

		in, err := resolveMap(t, nil, mapSource{"labels": {"env=prod", "tier=web"}})
		if err != nil || len(in.Labels) != 2 || in.Labels["env"] != "prod" {
			t.Errorf("got %v, %v", in.Labels, err)
		}
	})
}

func TestMapFlagErrors(t *testing.T) {
	t.Parallel()

	for args, want := range map[string]string{
		"--label novalue":                     `--label "novalue" is not key=value`,
		"--label =x":                          `--label "=x" has an empty key`,
		"--limit cpu=many":                    `--limit "cpu=many" is not a whole number`,
		"--label a=1 --label a=2":             `--label "a=2" repeats the key "a"`,
		"--label a=1 --label b=2 --label a=3": `--label "a=3" repeats the key "a"`,
	} {
		_, err := resolveMap(t, nil, nil, strings.Fields(args)...)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", args, err, want)
		}
	}

	_, err := resolveMap(t, map[string]string{"DEMO_LABELS": "a=1,a=2"}, nil)
	if err == nil || !strings.Contains(err.Error(), `repeats the key "a"`) ||
		!strings.Contains(err.Error(), "DEMO_LABELS") {
		t.Errorf("environment: got %v", err)
	}
}

func TestMapFlagHelp(t *testing.T) {
	t.Parallel()

	var text strings.Builder

	for _, page := range mapApp().Pages() {
		for _, e := range page.Flags {
			text.WriteString(e.Name + "|" + e.Type + "|" + e.Default + "\n")
		}
	}

	for _, want := range []string{"label|key=value|\n", "limit|key=value|\n", "base|key=value|env=dev,zone=a\n"} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("missing %q in\n%s", want, text.String())
		}
	}
}

func TestMapFlagUnsupported(t *testing.T) {
	t.Parallel()

	type bad struct{ M map[int]string }

	app := oneCommand(func(b *sealeye.Binder, in *bad) { b.Flag(&in.M, "m", "", "") })
	if len(app.Check()) == 0 {
		t.Error("a map with integer keys should be rejected")
	}
}

func TestMapDefaultIsInKeyOrder(t *testing.T) {
	t.Parallel()

	type ordered struct{ M map[string]string }

	app := oneCommand(func(b *sealeye.Binder, in *ordered) {
		in.M = map[string]string{"a": "1", "a-b": "2"}
		b.Flag(&in.M, "m", "", "")
	})

	for _, page := range app.Pages() {
		for _, e := range page.Flags {
			if e.Name == "m" && e.Default != "a=1,a-b=2" {
				t.Errorf("default is %q", e.Default)
			}
		}
	}
}
