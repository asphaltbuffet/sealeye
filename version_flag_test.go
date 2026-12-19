package sealeye_test

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/version"
)

func TestVersionFlag(t *testing.T) {
	t.Parallel()

	app := newTestApp()
	opened := countingConfig(app, mapSource{}, nil)

	want := "demo " + version.Get().String() + "\n"
	for _, line := range []string{"--version", "add aoc --version", "--version -qq"} {
		invoke(t, app, args(line)).want(t, 0, want, "")
	}

	got := invoke(t, app, args("--version --json"))

	var info version.Info
	if err := json.Unmarshal([]byte(got.stdout), &info); err != nil || info != version.Get() || got.Code != 0 {
		t.Errorf("got %+v, %v, code %d", info, err, got.Code)
	}

	if len(*opened) != 0 {
		t.Error("config was opened")
	}

	if bad := invoke(t, app, args("--version --nope")); bad.Code != 2 {
		t.Errorf("code %d, want 2", bad.Code)
	}

	if help := invoke(t, app, args("--version --help")); !strings.Contains(help.stdout, "Usage:") {
		t.Errorf("help should win: %s", help.stdout)
	}

	broken := app.Invoke(t.Context(), sealeye.Invocation{Args: []string{"--version"}, Stdout: brokenWriter{}})
	if broken.Code != 1 {
		t.Errorf("code %d", broken.Code)
	}
}

func TestVersionFromLinkerFlags(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("builds a program")
	}

	binary := filepath.Join(t.TempDir(), "versionapp")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}

	flags := "-X github.com/asphaltbuffet/sealeye/version.Version=9.9.9"

	build := exec.CommandContext(t.Context(), "go", "build", "-ldflags", flags, "-o", binary, "./testdata/versionapp")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	out, err := exec.CommandContext(t.Context(), binary, "--version").Output()
	if err != nil || !strings.HasPrefix(string(out), "versionapp 9.9.9") {
		t.Errorf("got %q, %v", out, err)
	}
}
