// Package version holds a program's version, commit and build date.
//
// Set them when building:
//
//	go build -ldflags "-X github.com/asphaltbuffet/sealeye/version.Version=1.2.3"
//
// Anything left unset comes from the build information that Go embeds.
package version

import (
	"cmp"
	"runtime/debug"
	"strings"
)

// Set these with -ldflags -X. Read them through [Get].
var (
	Version string
	Commit  string
	Date    string
)

// Info describes one build of a program.
type Info struct {
	Version string `json:"version"`
	Commit  string `json:"commit,omitempty"`
	Date    string `json:"date,omitempty"`
}

const shortCommit = 7

// Get returns the running program's version. Version is "dev" if it's unknown.
func Get() Info {
	build, _ := debug.ReadBuildInfo()

	return fromBuild(Info{Version: Version, Commit: Commit, Date: Date}, build)
}

// String returns the version with its commit and date, such as
// "1.2.3 (abc1234, 2026-12-18T10:00:00Z)".
func (i Info) String() string {
	var details []string

	if i.Commit != "" {
		details = append(details, i.Commit[:min(shortCommit, len(i.Commit))])
	}

	if i.Date != "" {
		details = append(details, i.Date)
	}

	if len(details) == 0 {
		return i.Version
	}

	return i.Version + " (" + strings.Join(details, ", ") + ")"
}

// fromBuild fills the empty fields of i.
func fromBuild(i Info, b *debug.BuildInfo) Info {
	if b != nil {
		if b.Main.Version != "(devel)" {
			i.Version = cmp.Or(i.Version, b.Main.Version)
		}

		for _, s := range b.Settings {
			switch s.Key {
			case "vcs.revision":
				i.Commit = cmp.Or(i.Commit, s.Value)
			case "vcs.time":
				i.Date = cmp.Or(i.Date, s.Value)
			}
		}
	}

	i.Version = cmp.Or(i.Version, "dev")

	return i
}
