package sealeye_test

import (
	"errors"
	"testing"
	"time"

	"github.com/asphaltbuffet/sealeye"
)

// mapSource is a config file held in memory.
type mapSource map[string][]string

func (m mapSource) Lookup(key string) (sealeye.Value, bool, error) {
	v, ok := m[key]

	return sealeye.Value{Strings: v, Origin: "demo.toml"}, ok, nil
}

type sourceInput struct {
	Lang    string
	Timeout *time.Duration
	Tags    []string
	Retries int
}

func sourceApp() *sealeye.App {
	return oneCommand(func(b *sealeye.Binder, in *sourceInput) {
		in.Lang = "go"
		b.Flag(&in.Lang, "lang", "l", "", sealeye.OneOf("go", "py", "rs", "c")).
			Env("DEMO_LANGUAGE", "DEMO_LANG").Config("language")
		b.Flag(&in.Timeout, "timeout", "", "").Config("timeout")
		b.Flag(&in.Tags, "tag", "", "").Env("DEMO_TAGS").Config("tags")
		b.Flag(&in.Retries, "retries", "", "").Config("retries")
	})
}

func TestPrecedence(t *testing.T) {
	t.Parallel()

	config := mapSource{"language": {"py"}}

	tests := map[string]struct {
		inv  sealeye.Invocation
		want string
	}{
		"default": {sealeye.Invocation{Args: []string{"do"}}, "go"},
		"config":  {sealeye.Invocation{Args: []string{"do"}, Source: config}, "py"},
		"environment": {sealeye.Invocation{
			Args: []string{"do"}, Source: config, Env: map[string]string{"DEMO_LANGUAGE": "rs"},
		}, "rs"},
		"second environment name": {sealeye.Invocation{
			Args: []string{"do"}, Source: config, Env: map[string]string{"DEMO_LANG": "rs"},
		}, "rs"},
		"flag": {sealeye.Invocation{
			Args: []string{"do", "-lc"}, Source: config, Env: map[string]string{"DEMO_LANGUAGE": "rs"},
		}, "c"},
		"empty environment is unset": {sealeye.Invocation{
			Args: []string{"do"}, Source: config, Env: map[string]string{"DEMO_LANGUAGE": ""},
		}, "py"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, err := resolve[sourceInput](t, sourceApp(), tt.inv)
			if err != nil || got.Lang != tt.want {
				t.Errorf("got %q, %v, want %q", got.Lang, err, tt.want)
			}
		})
	}
}

func TestOtherTypesFromSources(t *testing.T) {
	t.Parallel()

	got, err := resolve[sourceInput](t, sourceApp(), args("do"))
	if err != nil || got.Timeout != nil {
		t.Errorf("unset pointer: got %v, %v", got.Timeout, err)
	}

	inv := args("do")
	inv.Source = mapSource{"timeout": {"30s"}, "tags": {"a,b", "c"}, "retries": {"3"}}

	got, err = resolve[sourceInput](t, sourceApp(), inv)
	if err != nil {
		t.Fatal(err)
	}

	if got.Timeout == nil || *got.Timeout != 30*time.Second || len(got.Tags) != 2 || got.Retries != 3 {
		t.Errorf("got %+v", got)
	}

	inv.Env = map[string]string{"DEMO_TAGS": "x,y,z"}

	got, err = resolve[sourceInput](t, sourceApp(), inv)
	if err != nil || len(got.Tags) != 3 {
		t.Errorf("list from environment: got %q, %v", got.Tags, err)
	}
}

func TestMessagesNameTheSource(t *testing.T) {
	t.Parallel()

	inv := args("do")
	inv.Source = mapSource{"language": {"pyton"}, "retries": {"1", "2"}}
	_, err := sourceApp().Resolve(t.Context(), inv)
	wantProblems(t, err,
		`--lang "pyton" (from demo.toml) must be one of: go, py, rs, c`,
		`--retries "1,2" (from demo.toml) needs exactly one value`)

	inv.Env = map[string]string{"DEMO_LANGUAGE": "pyton"}
	inv.Source = nil
	_, err = sourceApp().Resolve(t.Context(), inv)
	wantProblems(t, err, `--lang "pyton" (from DEMO_LANGUAGE) must be one of: go, py, rs, c`)
}

func TestRequiredFlagFromAnySource(t *testing.T) {
	t.Parallel()

	app := oneCommand(func(b *sealeye.Binder, in *values) {
		b.Flag(&in.A, "identity", "", "").Env("DEMO_ID").Config("id").Required()
	})

	for name, inv := range map[string]sealeye.Invocation{
		"environment": {Args: []string{"do"}, Env: map[string]string{"DEMO_ID": "x"}},
		"config":      {Args: []string{"do"}, Source: mapSource{"id": {"x"}}},
	} {
		if got, err := resolve[values](t, app, inv); err != nil || got.A != "x" {
			t.Errorf("%s: got %q, %v", name, got.A, err)
		}
	}

	_, err := app.Resolve(t.Context(), args("do"))
	wantProblems(t, err, "--identity is required")

	// Config isn't read after a mistake, so don't claim the flag is missing.
	_, err = app.Resolve(t.Context(), args("do --nope"))
	wantProblems(t, err, "unknown flag --nope")
}

// countingConfig adds a config flag to app and records the paths it opens.
func countingConfig(app *sealeye.App, source sealeye.Source, err error) *[]string {
	var opened []string

	app.Config = &sealeye.Config{
		Flag: "config-file", Short: "c", Help: "config file",
		Open: func(path string, _ func(string) (string, bool)) (sealeye.Source, error) {
			opened = append(opened, path)

			return source, err
		},
	}

	return &opened
}

func TestConfigIsReadOnlyWhenNeeded(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		line string
		env  map[string]string
		want []string
	}{
		"needed, read once":     {"do", nil, []string{""}},
		"path after command":    {"do -c my.toml", nil, []string{"my.toml"}},
		"path before command":   {"-c my.toml do", nil, []string{"my.toml"}},
		"everything from flags": {"do --lang go --timeout 1s --tag a --retries 1", nil, nil},
		"flags and environment": {
			"do --timeout 1s --retries 1", map[string]string{"DEMO_LANGUAGE": "go", "DEMO_TAGS": "a"}, nil,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			app := sourceApp()
			opened := countingConfig(app, mapSource{}, nil)

			inv := args(tt.line)
			inv.Env = tt.env

			if _, err := resolve[sourceInput](t, app, inv); err != nil {
				t.Fatal(err)
			}

			if len(*opened) != len(tt.want) || len(tt.want) == 1 && (*opened)[0] != tt.want[0] {
				t.Errorf("opened %q, want %q", *opened, tt.want)
			}
		})
	}
}

func TestNoConfigCommand(t *testing.T) {
	t.Parallel()

	cmd := newAoC()
	cmd.NoConfig = true
	app := appOf(cmd)
	opened := countingConfig(app, mapSource{"language": {"py"}}, nil)

	got, err := resolve[aocInput](t, app, args("aoc u"))
	if err != nil || got.Language != "" {
		t.Errorf("got %+v, %v", got, err)
	}

	for _, line := range []string{"aoc u -c x", "-c x aoc u"} {
		_, err = app.Resolve(t.Context(), args(line))
		wantProblems(t, err, "this command does not use a config file")
	}

	if len(*opened) != 0 {
		t.Errorf("opened %q", *opened)
	}
}

func TestConfigThatDoesNotLoad(t *testing.T) {
	t.Parallel()

	broken := errors.New("bad syntax")
	app := sourceApp()
	opened := countingConfig(app, nil, broken)

	_, err := app.Resolve(t.Context(), args("do"))
	if !errors.Is(err, broken) || err.Error() != "loading config: bad syntax" {
		t.Errorf("got %v", err)
	}

	if _, ok := errors.AsType[*sealeye.UsageError](err); ok {
		t.Error("a broken config file is not a usage mistake")
	}

	if len(*opened) != 1 {
		t.Errorf("opened %d times", len(*opened))
	}
}

func TestOpenSeesTheRunsEnvironment(t *testing.T) {
	t.Parallel()

	app := sourceApp()
	app.Config = &sealeye.Config{Open: func(_ string, getenv func(string) (string, bool)) (sealeye.Source, error) {
		home, _ := getenv("HOME")

		return mapSource{"language": {home}}, nil
	}}

	inv := args("do")
	inv.Env = map[string]string{"HOME": "py"}

	got, err := resolve[sourceInput](t, app, inv)
	if err != nil || got.Lang != "py" {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestConfigFlagIsBuiltIn(t *testing.T) {
	t.Parallel()

	app := oneCommand(func(b *sealeye.Binder, in *values) { b.Flag(&in.A, "config-file", "", "") })
	countingConfig(app, nil, nil)

	errs := app.Check()
	if len(errs) != 1 || errs[0].Error() != "demo do: flag --config-file clashes with a built-in flag" {
		t.Errorf("got %v", errs)
	}
}
