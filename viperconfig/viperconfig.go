// Package viperconfig fills sealeye flags from a config file read by Viper.
package viperconfig

import (
	"encoding"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/spf13/cast"
	"github.com/spf13/viper"

	"github.com/asphaltbuffet/sealeye"
)

// Setup loads the file at path into v. path is empty if the flag wasn't used;
// Setup then decides where to look, and whether it's an error to find nothing.
// getenv reads the run's environment; use it instead of [os.Getenv], so that tests
// stay isolated.
type Setup func(v *viper.Viper, path string, getenv func(name string) (string, bool)) error

// New returns a config whose file is chosen with the named flag. setup loads
// the file into a new Viper for each run that needs it.
func New(flag, short string, setup Setup) *sealeye.Config {
	return &sealeye.Config{
		Flag: flag, Short: short, Help: "config file",
		Open: func(path string, getenv func(string) (string, bool)) (sealeye.Source, error) {
			v := viper.New()

			if err := setup(v, path, getenv); err != nil {
				if file := v.ConfigFileUsed(); file != "" && !strings.Contains(err.Error(), file) {
					return nil, fmt.Errorf("%s: %w", file, err)
				}

				return nil, err
			}

			return &source{viper: v}, nil
		},
	}
}

// From returns the Viper loaded for this run, for settings that aren't flags.
// Treat it as read-only.
func From(io *sealeye.IO) (*viper.Viper, error) {
	s, err := io.Source()
	if err != nil {
		return nil, err
	}

	loaded, ok := s.(*source)
	if !ok {
		return nil, errors.New("config was not loaded by viperconfig; in a test, use sealeyetest.UseConfig")
	}

	return loaded.viper, nil
}

type source struct{ viper *viper.Viper }

func (s *source) Lookup(key string) (sealeye.Value, bool) {
	if !s.viper.IsSet(key) {
		return sealeye.Value{}, false
	}

	origin := "config defaults"
	if s.viper.InConfig(key) {
		origin = filepath.Base(s.viper.ConfigFileUsed())
	}

	return sealeye.Value{Strings: texts(s.viper.Get(key)), Origin: origin}, true
}

// texts turns a setting into the text a flag would have been given.
func texts(value any) []string {
	if reflect.ValueOf(value).Kind() == reflect.Slice {
		if list, err := cast.ToStringSliceE(value); err == nil {
			return list
		}
	}

	if m, ok := value.(encoding.TextMarshaler); ok {
		if text, err := m.MarshalText(); err == nil {
			return []string{string(text)}
		}
	}

	if text, err := cast.ToStringE(value); err == nil {
		return []string{text}
	}

	return []string{fmt.Sprint(value)}
}
