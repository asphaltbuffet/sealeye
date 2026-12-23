// Package viperconfig fills sealeye flags from a config file read by Viper.
package viperconfig

import (
	"encoding"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/spf13/cast"
	"github.com/spf13/viper"

	"github.com/asphaltbuffet/sealeye"
)

// ErrSkipped is the error of [Unwrap] when --no-config skipped the config file.
// A handler that has its own config type decides what no config means.
var ErrSkipped = errors.New("the config file was skipped with --no-config")

// Setup loads the file at path into v. path is empty if the flag wasn't used;
// Setup then decides where to look, and whether it's an error to find nothing.
// getenv reads the run's environment; use it instead of [os.Getenv], so that tests
// stay isolated. Setup does not run for a run that used --no-config.
type Setup func(v *viper.Viper, path string, getenv func(name string) (string, bool)) error

// New returns a config whose file is chosen with the named flag. setup loads
// the file into a new Viper for each run that needs it. Handlers get the Viper
// from [From]. To keep a config type of your own, use [Wrap].
func New(flag, short string, setup Setup) *sealeye.Config {
	return Wrap(flag, short, func(path string, getenv func(string) (string, bool)) (*viper.Viper, *viper.Viper, error) {
		v := viper.New()

		if err := setup(v, path, getenv); err != nil {
			if file := v.ConfigFileUsed(); file != "" && !strings.Contains(err.Error(), file) {
				return nil, nil, fmt.Errorf("%s: %w", file, err)
			}

			return nil, nil, err
		}

		return v, v, nil
	})
}

// Wrap is like [New] for an app that has its own config type. load returns that
// value, which handlers get from [Unwrap], and the Viper that flags are read from.
func Wrap[T any](
	flag, short string,
	load func(path string, getenv func(name string) (string, bool)) (T, *viper.Viper, error),
) *sealeye.Config {
	return &sealeye.Config{
		Flag: flag, Short: short, Help: "config file",
		Open: func(path string, getenv func(string) (string, bool)) (sealeye.Source, error) {
			value, v, err := load(path, getenv)
			if err != nil {
				return nil, err
			}

			return &source[T]{value: value, viper: v}, nil
		},
	}
}

// From returns the Viper that [New] loaded for this run, for settings that
// aren't flags. Treat it as read-only. With --no-config it is an empty Viper
// and the error is nil: [Setup] did not run, so neither did its defaults or any check it
// makes. Use [Unwrap] with [Wrap] to be told, through [ErrSkipped].
func From(io *sealeye.IO) (*viper.Viper, error) {
	s, err := io.Source()
	if err != nil {
		return nil, err
	}

	if _, ok := s.(sealeye.EmptySource); ok {
		return viper.New(), nil
	}

	return Unwrap[*viper.Viper](io)
}

// Unwrap returns the value that [Wrap] loaded for this run. With --no-config
// nothing was loaded, and Unwrap returns [ErrSkipped].
func Unwrap[T any](io *sealeye.IO) (T, error) {
	var zero T

	s, err := io.Source()
	if err != nil {
		return zero, err
	}

	if _, ok := s.(sealeye.EmptySource); ok {
		return zero, ErrSkipped
	}

	loaded, ok := s.(*source[T])
	if !ok {
		return zero, fmt.Errorf("config was not loaded as a %T; in a test, use sealeyetest.UseConfig", zero)
	}

	return loaded.value, nil
}

type source[T any] struct {
	value T
	viper *viper.Viper
}

func (s *source[T]) Lookup(key string) (sealeye.Value, bool, error) {
	if !s.viper.IsSet(key) {
		return sealeye.Value{}, false, nil
	}

	origin := "config defaults"
	if s.viper.InConfig(key) {
		origin = filepath.Base(s.viper.ConfigFileUsed())
	}

	strings, err := texts(s.viper.Get(key))

	return sealeye.Value{Strings: strings, Origin: origin}, true, err
}

// texts turns a setting into the text a flag would have been given. A table
// becomes key=value entries in key order; a value in it that is itself a table
// or a list is an error.
func texts(value any) ([]string, error) {
	if reflect.ValueOf(value).Kind() == reflect.Map {
		m, err := cast.ToStringMapE(value)
		if err != nil {
			return nil, err
		}

		entries := make([]string, 0, len(m))

		for _, k := range slices.Sorted(maps.Keys(m)) {
			text, castErr := cast.ToStringE(m[k])
			if castErr != nil {
				return nil, fmt.Errorf("entry %q is a table or list, not a single value", k)
			}

			entries = append(entries, k+"="+text)
		}

		return entries, nil
	}

	if reflect.ValueOf(value).Kind() == reflect.Slice {
		if list, err := cast.ToStringSliceE(value); err == nil {
			return list, nil
		}
	}

	if m, ok := value.(encoding.TextMarshaler); ok {
		if text, err := m.MarshalText(); err == nil {
			return []string{string(text)}, nil
		}
	}

	if text, err := cast.ToStringE(value); err == nil {
		return []string{text}, nil
	}

	return []string{fmt.Sprint(value)}, nil
}
