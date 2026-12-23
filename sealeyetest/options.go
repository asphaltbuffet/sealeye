package sealeyetest

import (
	"bytes"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/asphaltbuffet/sealeye"
)

// Option sets up one run.
type Option func(*settings)

type settings struct {
	env       map[string]string
	config    memory
	useConfig bool
	stdin     string
	terminal  bool
	marked    bool
	answers   map[string]string
	asked     map[string]bool
	now       time.Time
	location  *time.Location
	files     *Files
}

// memory is a [sealeye.Source] without a file.
type memory map[string][]string

func (m memory) Lookup(key string) (sealeye.Value, bool, error) {
	values, ok := m[key]

	return sealeye.Value{Strings: values, Origin: "test config"}, ok, nil
}

// Env sets an environment variable. Nothing else is set: a run can't see the
// real environment.
func Env(name, value string) Option {
	return func(s *settings) { s.env[name] = value }
}

// Config sets a config key, without a config file. A list has several values.
func Config(key string, values ...string) Option {
	return func(s *settings) { s.config[key] = values }
}

// UseConfig opens the app's real config file, as the program would. Without it
// the file is opened only if the command line names one.
func UseConfig() Option {
	return func(s *settings) { s.useConfig = true }
}

// Stdin supplies standard input. Prompts read it only with [Terminal].
func Stdin(text string) Option {
	return func(s *settings) { s.stdin = text }
}

// Terminal makes all three streams look like a terminal.
func Terminal() Option {
	return func(s *settings) { s.terminal = true }
}

// Marked shows the styles in a result as marks, such as "«good:passed»", so that a
// test can check them without escape codes. As in the real program, there are none
// without a UI or with NO_COLOR. It can't be combined with [Terminal].
func Marked() Option {
	return func(s *settings) { s.marked = true }
}

// Answer answers a prompt. question is the text given to Ask, Secret, Choose or
// Confirm; Confirm takes "yes" or "no", and Choose takes a number or a name.
// Once one answer is given, a question
// without an answer fails the test, and so does an answer that isn't used.
func Answer(question, answer string) Option {
	return func(s *settings) { s.answers[question] = answer }
}

// Now fixes the time that "now", "today" and "2h ago" are relative to. Without
// it a run reads the clock once.
func Now(t time.Time) Option {
	return func(s *settings) { s.now = t }
}

// Location fixes what local time means for dates and days, so that a test gives
// the same result on every machine. Without it a run uses [time.Local].
func Location(loc *time.Location) Option {
	return func(s *settings) { s.location = loc }
}

// WithFiles gives a run these files to read and write. Without it no file
// exists and none can be written.
func WithFiles(f *Files) Option {
	return func(s *settings) { s.files = f }
}

func newSettings(opts []Option) *settings {
	s := &settings{
		env: map[string]string{}, config: memory{}, answers: map[string]string{}, asked: map[string]bool{},
	}
	for _, opt := range opts {
		opt(s)
	}

	return s
}

func (s *settings) invocation(t testing.TB, hasConfig bool, args []string, out *Output) sealeye.Invocation {
	t.Helper()

	inv := sealeye.Invocation{
		Args: args, Env: s.env, Stdin: strings.NewReader(s.stdin), Stdout: &out.Stdout, Stderr: &out.Stderr,
		StdinTTY: s.terminal, StdoutTTY: s.terminal, StderrTTY: s.terminal,
	}

	inv.Location = s.location
	inv.Dir = "/"

	if s.files != nil {
		inv.Files = s.files
	}

	if !s.now.IsZero() {
		inv.Now = func() time.Time { return s.now }
	}

	if s.marked {
		if s.terminal {
			t.Fatal("Marked and Terminal can't be combined")
		}

		// Only stdout may have colour, and it has no known width.
		inv.StdoutTTY, inv.Size = true, func() (int, int) { return 0, 0 }
	}

	if !s.useConfig && (hasConfig || len(s.config) > 0) {
		inv.Source = s.config
	}

	if len(s.answers) > 0 {
		inv.Answer = func(question string) (string, bool) {
			answer, ok := s.answers[question]
			if !ok {
				t.Errorf("no answer for the question %q", question)
			}

			s.asked[question] = true

			return answer, ok
		}
	}

	return inv
}

// checkConfig rejects settings that the real program could never read.
func (s *settings) checkConfig(t testing.TB, app *sealeye.App) {
	t.Helper()

	if app.Config == nil && len(s.config) > 0 {
		t.Fatalf("Config sets %q, but the app has no config", slices.Sorted(maps.Keys(s.config)))
	}
}

func (s *settings) checkAnswers(t testing.TB) {
	t.Helper()

	for _, question := range slices.Sorted(maps.Keys(s.answers)) {
		if !s.asked[question] {
			t.Errorf("the question %q was never asked", question)
		}
	}
}

// Output is what a handler wrote.
type Output struct {
	Stdout, Stderr bytes.Buffer
}
