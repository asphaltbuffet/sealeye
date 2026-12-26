package sealeye

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
)

// IO is a command's connection to the outside world. Use it instead of the os
// package, so that the command behaves the same in a test.
type IO struct {
	In io.Reader

	// Out is for a command's result. Commands normally return their result and
	// leave Out alone; one that returns [None] may write here itself.
	Out io.Writer

	// Err is for everything else. Status and Warn are usually a better choice.
	Err io.Writer

	// Files reads and writes files. A relative path is relative to the
	// directory the program was started in.
	Files Files

	session *session
	lines   *bufio.Reader // In, for prompts
	output  *resultWriter // Out, unless the handler replaces it
}

// NewIO returns an IO for calling a handler directly. Args is ignored.
func NewIO(inv Invocation) *IO {
	return new(App).newSession(inv).newIO()
}

func (s *session) newIO() *IO {
	streams := &IO{In: s.inv.Stdin, Out: s.inv.Stdout, Err: s.inv.Stderr, session: s}

	streams.Files = s.files()

	if streams.In == nil {
		streams.In = strings.NewReader("")
	}

	if streams.Out == nil {
		streams.Out = io.Discard
	}

	if streams.Err == nil {
		streams.Err = io.Discard
	}

	s.display.out = streams.Err
	streams.Err = s.display.share(streams.Err)
	streams.output = &resultWriter{Writer: streams.Out}
	streams.Out = streams.output

	if s.inv.StdoutTTY {
		streams.Out = s.display.share(streams.Out)
	}

	// Prompts read ahead, so a handler must read from the same buffer.
	streams.lines = bufio.NewReader(streams.In)
	streams.In = streams.lines

	return streams
}

// maxQuiet is the level that shows only errors and JSON.
const maxQuiet = 2

// Quiet returns how much to hide: 0 for nothing, 1 for progress and status, and
// 2 for warnings and text results too.
func (s *IO) Quiet() int { return min(int(s.session.globals.quiet), maxQuiet) }

// JSON reports whether the result will be printed as JSON.
func (s *IO) JSON() bool { return s.session.json() }

// Plain reports whether animation and colour are turned off.
func (s *IO) Plain() bool { return s.session.globals.plain }

// Interactive reports whether there is someone to answer a question.
func (s *IO) Interactive() bool {
	inv := s.session.inv

	return inv.Answer != nil || inv.StdinTTY && inv.StderrTTY
}

// Getenv returns an environment variable and whether it is set.
func (s *IO) Getenv(name string) (string, bool) { return s.session.getenv(name) }

// Source returns the app's settings, loading the config file if this run hasn't
// yet. It is an error if the app or the command has no config.
func (s *IO) Source() (Source, error) {
	source, err := s.session.source()

	switch {
	case err != nil:
		return nil, err
	case s.session.info.noConfig:
		return nil, errors.New(noConfigMessage)
	case source == nil:
		return nil, errors.New("this app has no config")
	}

	return source, nil
}

// Status prints a line about what is happening, such as "Token updated". It is
// hidden by --quiet and --json.
//
//nolint:goprintffuncname // the short name reads better at the call
func (s *IO) Status(format string, args ...any) {
	if s.Quiet() == 0 && !s.JSON() {
		fmt.Fprintf(s.Err, format+"\n", args...)
	}
}

// Warn prints a line that starts with "warning: ". It is hidden by -qq.
//
//nolint:goprintffuncname // the short name reads better at the call
func (s *IO) Warn(format string, args ...any) {
	if s.Quiet() < maxQuiet {
		paint := s.session.styler(s.session.inv.StderrTTY)
		_, _ = io.WriteString(
			s.Err,
			warningLine(paint, fmt.Sprintf(format, args...)),
		) // there is nowhere to report this
	}
}

// files is what the program supplies, with relative paths made absolute.
func (s *session) files() Files {
	files := s.inv.Files
	if files == nil {
		files = noFiles{}
	}

	return relativeFiles{files: files, dir: s.inv.Dir}
}
