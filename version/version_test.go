package version

import (
	"runtime/debug"
	"testing"
)

func build(version string, settings ...string) *debug.BuildInfo {
	b := &debug.BuildInfo{Main: debug.Module{Version: version}}
	for i := 0; i < len(settings); i += 2 {
		b.Settings = append(b.Settings, debug.BuildSetting{Key: settings[i], Value: settings[i+1]})
	}

	return b
}

func TestFromBuild(t *testing.T) {
	t.Parallel()

	vcs := build("v1.0.0", "vcs.revision", "abc1234def", "vcs.time", "2026-12-18T10:00:00Z")

	tests := map[string]struct {
		set   Info
		build *debug.BuildInfo
		want  Info
	}{
		"everything from the build": {Info{}, vcs, Info{"v1.0.0", "abc1234def", "2026-12-18T10:00:00Z"}},
		"set fields win":            {Info{"2.0.0", "fff", "today"}, vcs, Info{"2.0.0", "fff", "today"}},
		"only empty fields filled":  {Info{Version: "2.0.0"}, vcs, Info{"2.0.0", "abc1234def", "2026-12-18T10:00:00Z"}},
		"development build":         {Info{}, build("(devel)"), Info{Version: "dev"}},
		"empty version":             {Info{}, build(""), Info{Version: "dev"}},
		"no build information":      {Info{}, nil, Info{Version: "dev"}},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := fromBuild(tt.set, tt.build); got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestString(t *testing.T) {
	t.Parallel()

	for want, info := range map[string]Info{
		"1.2.3 (abc1234, 2026-12-18T10:00:00Z)": {"1.2.3", "abc1234def", "2026-12-18T10:00:00Z"},
		"1.2.3 (abc)":                           {"1.2.3", "abc", ""},
		"1.2.3 (today)":                         {"1.2.3", "", "today"},
		"dev":                                   {Version: "dev"},
	} {
		if got := info.String(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestGetNeverReturnsAnEmptyVersion(t *testing.T) {
	t.Parallel()

	if Get().Version == "" {
		t.Error("empty version")
	}
}
