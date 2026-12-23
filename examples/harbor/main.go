// Command harbor is an example of a program built with Sealeye. It pretends to
// watch seals: its data is invented, and it changes nothing on your computer.
package main

import (
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/spf13/viper"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/charmui"
	"github.com/asphaltbuffet/sealeye/viperconfig"
)

//go:generate go test . -run Reference -update

func main() { sealeye.Main(newHarbor()) }

func newHarbor() *sealeye.App {
	return &sealeye.App{
		Name:  "harbor",
		Short: "watch seals from the harbor",
		Long: "Watch seals from the harbor.\n\n" +
			"This is an example program for the Sealeye library. Its data is invented,\n" +
			"and it changes nothing on your computer.",
		EnvPrefix: "HARBOR",
		UI:        charmui.New(),
		Config:    viperconfig.New("config-file", "c", loadConfig),
		Shared:    shareLogbook(),
		Commands: sealeye.Commands{
			sealeye.Section("Sightings", newList(), newSurvey(), newLog(), newShare(), newScope()),
			newCharts(),
			newLogin(),
		},
	}
}

// loadConfig reads ~/.harbor.toml, which doesn't have to exist, or the file the
// user named, which does.
func loadConfig(v *viper.Viper, path string, getenv func(string) (string, bool)) error {
	if path != "" {
		v.SetConfigFile(path)

		return v.ReadInConfig()
	}

	home, ok := getenv("HOME")
	if !ok {
		return nil
	}

	v.SetConfigFile(filepath.Join(home, ".harbor.toml"))

	if err := v.ReadInConfig(); !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}
