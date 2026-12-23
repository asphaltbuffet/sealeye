package sealeye

import (
	"fmt"
	"strings"
)

// Value is a setting found in a [Source].
type Value struct {
	Strings []string // one entry, unless the setting is a list
	Origin  string   // where it came from, for messages; usually a file name
}

// Source looks up settings by key. The viperconfig package has one for Viper.
// Lookup reports whether key is set. A setting that is set but can't be used, such as a
// table where a single value is needed, returns found true and an error; Value
// may then hold just the Origin.
type Source interface {
	Lookup(key string) (Value, bool, error)
}

// Config describes an app's config file. The file is opened at most once in a
// run, and only if a flag or a handler needs a setting from it.
type Config struct {
	// Flag and Short name the flag that chooses the file, such as "config-file"
	// and "c". An empty Flag means the file can't be chosen.
	Flag, Short string
	Help        string

	// Open loads the file. path is empty if the flag wasn't used. getenv reads
	// the run's environment; use it instead of [os.Getenv].
	Open func(path string, getenv func(name string) (string, bool)) (Source, error)
}

// EmptySource is what [IO.Source] returns when --no-config skipped the config
// file: every setting looks absent. A source that the host injected through
// [Invocation.Source] is not skipped.
type EmptySource struct{}

// Lookup finds nothing.
func (EmptySource) Lookup(string) (Value, bool, error) { return Value{}, false, nil }

const noConfigMessage = "this command does not use a config file"

// openSource returns the run's settings, or nil if it has none.
func (s *session) openSource() (Source, error) {
	chosen := s.globals.configFlag != nil && s.globals.configFlag.given

	switch config := s.app.Config; {
	case s.info.noConfig:
		return nil, nil //nolint:nilnil // a nil Source means there are no settings
	case s.configClash() != "":
		return nil, &UsageError{Problems: []string{s.configClash()}}
	case s.inv.Source != nil && !chosen:
		return s.inv.Source, nil
	case s.globals.noConfig && !chosen:
		return EmptySource{}, nil
	case config == nil || config.Open == nil:
		return nil, nil //nolint:nilnil // a nil Source means there are no settings
	default:
		source, err := config.Open(s.globals.configPath, s.getenv)
		if err != nil {
			return nil, fmt.Errorf("loading config: %w", err)
		}

		return source, nil
	}
}

func (s *session) getenv(name string) (string, bool) {
	value, ok := s.inv.Env[name]

	return value, ok
}

// fillFromEnv uses the first of the flag's variables that isn't empty.
func (s *session) fillFromEnv(f *FlagSpec) string {
	for _, name := range f.env {
		value, _ := s.getenv(name)
		if value == "" {
			continue
		}

		texts := []string{value}
		if repeats(f.target.Type()) {
			texts = strings.Split(value, ",")
		}

		f.set = true

		return f.fill(s.conv(), f.label(), texts, name)
	}

	return ""
}

// fillFromConfig fills every flag that nothing else has set.
func (s *session) fillFromConfig(flags []*FlagSpec) ([]string, error) {
	var problems []string

	for _, f := range flags {
		if f.set || f.config == "" {
			continue
		}

		source, err := s.source()
		if err != nil {
			return nil, err
		}

		if source == nil {
			break
		}

		value, ok, lookupErr := source.Lookup(f.config)
		if !ok {
			continue
		}

		f.set = true

		if lookupErr != nil {
			problems = append(problems, f.label()+" (from "+value.Origin+") "+lookupErr.Error())

			continue
		}

		if problem := f.fill(s.conv(), f.label(), value.Strings, value.Origin); problem != "" {
			problems = append(problems, problem)
		}
	}

	return problems, nil
}
