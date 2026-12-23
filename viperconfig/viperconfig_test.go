package viperconfig_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/spf13/viper"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/sealeyetest"
	"github.com/asphaltbuffet/sealeye/viperconfig"
)

type input struct {
	Language string
	Count    int
	Timeout  time.Duration
	Since    time.Time
	Tags     []string
	Level    string
	Missing  string
}

// newApp returns an app whose handler passes its IO to use.
func newApp(use func(*sealeye.IO) error) *sealeye.App {
	return &sealeye.App{
		Name: "demo",
		Config: viperconfig.New(
			"config-file",
			"c",
			func(v *viper.Viper, path string, getenv func(string) (string, bool)) error {
				if home, ok := getenv("DEMO_HOME"); ok {
					v.SetDefault("language", home)
				}

				v.SetDefault("level", "low")
				v.SetDefault("pause", time.Minute)

				if path == "" {
					return nil
				}

				v.SetConfigFile(path)

				return v.ReadInConfig()
			},
		),
		Root: &sealeye.Command[input, sealeye.None]{
			Input: func(b *sealeye.Binder, in *input) {
				b.Flag(&in.Language, "lang", "", "").Config("language")
				b.Flag(&in.Count, "count", "", "").Config("limits.count")
				b.Flag(&in.Timeout, "timeout", "", "").Config("timeout")
				b.Flag(&in.Since, "since", "", "").Config("since")
				b.Flag(&in.Tags, "tag", "", "").Config("tags")
				b.Flag(&in.Level, "level", "", "", sealeye.OneOf("low", "high")).Config("level")
				b.Flag(&in.Missing, "missing", "", "").Config("missing")
			},
			Run: func(_ context.Context, io *sealeye.IO, _ input) (sealeye.None, error) {
				return sealeye.None{}, use(io)
			},
		},
	}
}

func write(t *testing.T, text string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "demo.toml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestFlagsFromFile(t *testing.T) {
	t.Parallel()

	path := write(t, `
language = "py"
timeout = "30s"
since = 2026-12-18T10:00:00Z
tags = ["a", "b,c"]
[limits]
count = 3
`)

	got, err := sealeyetest.Parse[input](t, newApp(nil), "-c "+sealeyetest.Quote(path))
	if err != nil {
		t.Fatal(err)
	}

	want := input{
		Language: "py", Count: 3, Timeout: 30 * time.Second, Level: "low",
		Since: time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC), Tags: []string{"a", "b,c"},
	}
	if !got.Since.Equal(want.Since) {
		t.Errorf("since is %v", got.Since)
	}

	got.Since = want.Since
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestOrigin(t *testing.T) {
	t.Parallel()

	_, err := sealeyetest.Parse[input](t, newApp(nil), "-c "+sealeyetest.Quote(write(t, `level = "mid"`)))
	if err == nil || err.Error() != `--level "mid" (from demo.toml) must be one of: low, high` {
		t.Errorf("got %v", err)
	}

	app := newApp(nil)
	app.Root = &sealeye.Command[input, sealeye.None]{
		Input: func(b *sealeye.Binder, in *input) { b.Flag(&in.Count, "count", "", "").Config("pause") },
		Run:   func(context.Context, *sealeye.IO, input) (sealeye.None, error) { return sealeye.None{}, nil },
	}

	_, err = sealeyetest.Parse[input](t, app, "", sealeyetest.UseConfig())
	if err == nil || err.Error() != `--count "1m0s" (from config defaults) is not a whole number` {
		t.Errorf("got %v", err)
	}
}

func TestMalformedFile(t *testing.T) {
	t.Parallel()

	app := newApp(nil)
	line := "-c " + sealeyetest.Quote(write(t, `language = `))

	got := sealeyetest.Run(t, app, line)
	if got.Code != 1 || !strings.Contains(got.Stderr, "demo.toml") || !strings.Contains(got.Stderr, "loading config") {
		t.Errorf("got %+v", got)
	}

	if got = sealeyetest.Run(t, app, line+" --help"); got.Code != 0 {
		t.Errorf("help failed: %+v", got)
	}

	got = sealeyetest.Run(t, app, "-c /does/not/exist.toml")
	if got.Code != 1 || strings.Count(got.Stderr, "exist.toml") != 1 {
		t.Errorf("got %+v", got)
	}
}

func TestFrom(t *testing.T) {
	t.Parallel()

	var seen []*viper.Viper

	app := newApp(func(io *sealeye.IO) error {
		first, err1 := viperconfig.From(io)
		second, err2 := viperconfig.From(io)

		if first != second {
			t.Error("one run should load one Viper")
		}

		seen = append(seen, first)

		return errors.Join(err1, err2)
	})

	for range 2 {
		if got := sealeyetest.Run(t, app, "", sealeyetest.UseConfig()); got.Code != 0 {
			t.Fatal(got.Stderr)
		}
	}

	if seen[0] == seen[1] || seen[0].GetString("level") != "low" {
		t.Errorf("got %v", seen)
	}

	got := sealeyetest.Run(t, app, "", sealeyetest.Config("level", "high"))
	if got.Code != 1 || !strings.Contains(got.Stderr, "UseConfig") {
		t.Errorf("got %+v", got)
	}
}

func TestFromWithoutConfig(t *testing.T) {
	t.Parallel()

	if _, err := viperconfig.From(sealeye.NewIO(sealeye.Invocation{})); err == nil {
		t.Error("want an error")
	}
}

func TestSetupSeesTheRunsEnvironment(t *testing.T) {
	t.Parallel()

	got, err := sealeyetest.Parse[input](t, newApp(nil), "", sealeyetest.UseConfig(), sealeyetest.Env("DEMO_HOME", "x"))
	if err != nil || got.Language != "x" {
		t.Errorf("got %+v, %v", got, err)
	}
}

// ownConfig stands for an app's existing config type.
type ownConfig struct {
	path   string
	values *viper.Viper
}

func TestWrapKeepsTheAppsOwnType(t *testing.T) {
	t.Parallel()

	var seen ownConfig

	app := newApp(func(io *sealeye.IO) error {
		c, err := viperconfig.Unwrap[ownConfig](io)
		seen = c

		return err
	})
	app.Config = viperconfig.Wrap("config-file", "c",
		func(path string, _ func(string) (string, bool)) (ownConfig, *viper.Viper, error) {
			if path == "broken" {
				return ownConfig{}, nil, errors.New("no good")
			}

			v := viper.New()
			v.SetDefault("language", "zig")

			return ownConfig{path: path, values: v}, v, nil
		})

	in, err := sealeyetest.Parse[input](t, app, "-c x.toml")
	if err != nil || in.Language != "zig" {
		t.Errorf("got %+v, %v", in, err)
	}

	if got := sealeyetest.Run(t, app, "-c x.toml"); got.Code != 0 || seen.path != "x.toml" || seen.values == nil {
		t.Errorf("got %+v, %+v", got, seen)
	}

	if got := sealeyetest.Run(t, app, "-c broken"); got.Code != 1 || got.Stderr != "demo: loading config: no good\n" {
		t.Errorf("got %+v", got)
	}

	if _, err = viperconfig.Unwrap[ownConfig](sealeye.NewIO(sealeye.Invocation{Source: wrongSource{}})); err == nil {
		t.Error("want an error for a source of another type")
	}
}

type wrongSource struct{}

func (wrongSource) Lookup(string) (sealeye.Value, bool, error) { return sealeye.Value{}, false, nil }

func TestMapFlagFromTable(t *testing.T) {
	t.Parallel()

	type labels struct{ Labels map[string]string }

	app := &sealeye.App{
		Name: "demo",
		Config: viperconfig.New("config-file", "c",
			func(v *viper.Viper, path string, _ func(string) (string, bool)) error {
				v.SetConfigFile(path)

				return v.ReadInConfig()
			}),
		Root: &sealeye.Command[labels, sealeye.None]{
			Input: func(b *sealeye.Binder, in *labels) { b.Flag(&in.Labels, "label", "", "").Config("labels") },
			Run:   func(context.Context, *sealeye.IO, labels) (sealeye.None, error) { return sealeye.None{}, nil },
		},
	}

	path := write(t, "[labels]\nenv = \"prod\"\nreplicas = 3\nnote = \"a=b\"\n")

	got, err := sealeyetest.Parse[labels](t, app, "-c "+sealeyetest.Quote(path))
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{"env": "prod", "replicas": "3", "note": "a=b"}
	if !reflect.DeepEqual(got.Labels, want) {
		t.Errorf("got %v", got.Labels)
	}
}

func TestMapFlagFromNestedTable(t *testing.T) {
	t.Parallel()

	type labels struct{ Labels map[string]string }

	app := &sealeye.App{
		Name: "demo",
		Config: viperconfig.New("config-file", "c",
			func(v *viper.Viper, path string, _ func(string) (string, bool)) error {
				v.SetConfigFile(path)

				return v.ReadInConfig()
			}),
		Root: &sealeye.Command[labels, sealeye.None]{
			Input: func(b *sealeye.Binder, in *labels) { b.Flag(&in.Labels, "label", "", "").Config("labels") },
			Run:   func(context.Context, *sealeye.IO, labels) (sealeye.None, error) { return sealeye.None{}, nil },
		},
	}

	path := write(t, "[labels.env]\nname = \"prod\"\n")

	_, err := sealeyetest.Parse[labels](t, app, "-c "+sealeyetest.Quote(path))
	if err == nil || !strings.Contains(err.Error(), `--label`) ||
		!strings.Contains(err.Error(), `entry "env" is a table or list`) {
		t.Errorf("got %v", err)
	}
}

func TestNoConfigGivesAnEmptyViper(t *testing.T) {
	t.Parallel()

	path := write(t, `language = "py"`)

	var (
		v      *viper.Viper
		gotErr error
	)

	app := newApp(func(io *sealeye.IO) error {
		v, gotErr = viperconfig.From(io)

		return nil
	})

	got := sealeyetest.Run(t, app, "--no-config", sealeyetest.UseConfig())
	if got.Code != 0 || gotErr != nil || v == nil {
		t.Fatalf("got %+v, %v, %v", got, v, gotErr)
	}

	if v.IsSet("language") || v.IsSet("level") {
		t.Errorf("settings %v", v.AllSettings())
	}

	// The same flag and the file it would have read, side by side.
	got = sealeyetest.Run(t, app, "-c "+sealeyetest.Quote(path))
	if got.Code != 0 || !v.IsSet("language") {
		t.Errorf("without the flag: %+v, %v", got, v.AllSettings())
	}
}

func TestUnwrapAfterNoConfigIsSkipped(t *testing.T) {
	t.Parallel()

	var gotErr error

	app := newApp(func(io *sealeye.IO) error {
		_, gotErr = viperconfig.Unwrap[*viper.Viper](io)

		return nil
	})

	sealeyetest.Run(t, app, "--no-config", sealeyetest.UseConfig())

	if !errors.Is(gotErr, viperconfig.ErrSkipped) {
		t.Errorf("got %v", gotErr)
	}
}
