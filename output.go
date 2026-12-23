package sealeye

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"sync"

	"github.com/asphaltbuffet/sealeye/version"
)

// Exit codes that the library chooses itself.
const (
	codeFailure     = 1
	codeUsage       = 2
	codeInterrupted = 130
)

const noJSONMessage = "this command has no JSON output"

// json reports whether this run prints JSON. The environment variable is
// ignored for a command that has nothing to print.
func (s *session) json() bool {
	return s.globals.json && (!s.info.noResult || s.globals.jsonFlag.given)
}

// writeResult prints a command's result. Output is built before any of it is
// written, so a result that fails halfway prints nothing.
func (s *session) writeResult(streams *IO, value any) error {
	if _, none := value.(None); none || value == nil {
		return nil
	}

	var (
		out bytes.Buffer
		err error
	)

	switch {
	case s.json():
		enc := json.NewEncoder(&out)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		err = enc.Encode(value)
	case streams.Quiet() < maxQuiet:
		stdout := s.inv.StdoutTTY
		err = writeText(&styledWriter{Writer: &out, color: s.color(stdout), style: s.styler(stdout)}, value)
	}

	if err == nil && out.Len() > 0 {
		_, err = streams.Out.Write(out.Bytes())
	}

	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}

	return nil
}

func writeText(w io.Writer, value any) error {
	v := reflect.ValueOf(value)
	if v.Kind() == reflect.Pointer && v.IsNil() {
		return nil
	}

	if t, ok := value.(textWriter); ok {
		return t.WriteText(w)
	}

	// WriteText may be declared on the pointer type.
	p := reflect.New(v.Type())
	p.Elem().Set(v)

	if t, ok := reflect.TypeAssert[textWriter](p); ok {
		return t.WriteText(w)
	}

	text := v.String()
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}

	_, err := io.WriteString(w, text)

	return err
}

type errorJSON struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code     int      `json:"code"`
	Message  string   `json:"message"`
	Problems []string `json:"problems,omitempty"`
}

// report prints err, if it needs printing, and returns the exit code.
func (s *session) report(ctx context.Context, streams *IO, err error) int {
	if err == nil {
		return 0
	}

	if exit, ok := errors.AsType[*exitError](err); ok {
		return exit.code
	}

	usage, isUsage := errors.AsType[*UsageError](err)
	coded, isCoded := errors.AsType[*codeError](err)

	body := errorBody{Code: codeFailure, Message: err.Error()}

	switch {
	case isCoded:
		body.Code = coded.code
	case isUsage:
		body.Code = codeUsage
	case errors.Is(ctx.Err(), context.Canceled):
		// Whatever failed, it failed because the run was interrupted. A killed
		// child process, for one, does not report a cancelled context.
		return codeInterrupted
	}

	if isUsage {
		body.Problems = usage.Problems
	}

	style := s.styler(s.inv.StderrTTY)

	switch {
	case s.json():
		enc := json.NewEncoder(streams.Err)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(errorJSON{Error: body}) // there is nowhere left to report this
	case isUsage:
		for _, problem := range usage.Problems {
			fmt.Fprintf(streams.Err, "%s %s\n", style(RoleError, s.path+":"), problem)
		}

		fmt.Fprintf(streams.Err, "Usage: %s\n", s.usage())

		if f := s.globals.helpFlag; f != nil {
			fmt.Fprintf(streams.Err, "Run '%s %s' for more.\n", s.path, f.label())
		}
	default:
		fmt.Fprintf(streams.Err, "%s %s\n", style(RoleError, s.app.Name+":"), body.Message)
	}

	return body.Code
}

// usage is the command's usage line.
func (s *session) usage() string {
	tail := ""
	if s.call != nil && s.call.binder.dashes != nil {
		tail = " [-- " + s.call.binder.dashes.label() + "...]"
	}

	if s.call == nil {
		return s.path + " <command> [flags]"
	}

	var shapes []string

	none := false

	for _, f := range s.call.binder.forms {
		if len(f) == 0 {
			none = true
		} else {
			shapes = append(shapes, f.usage())
		}
	}

	args := strings.Join(shapes, " | ")

	switch {
	case args == "":
		return s.path + " [flags]" + tail
	case none:
		args = "[" + args + "]"
	case len(shapes) > 1:
		args = "(" + args + ")"
	}

	return s.path + " " + args + " [flags]" + tail
}

// wantsVersion reports whether to show the version instead of running a command.
func (s *session) wantsVersion() bool {
	return s.globals.version && len(s.parser.problems)+len(s.globalProblems) == 0
}

func (s *session) writeVersion(w io.Writer) error {
	info := version.Get()
	text := []byte(s.app.Name + " " + info.String() + "\n")

	if s.json() {
		indented, err := json.MarshalIndent(info, "", "  ")
		if err != nil {
			return fmt.Errorf("writing version: %w", err)
		}

		text = fmt.Appendln(nil, string(indented))
	}

	if _, err := w.Write(text); err != nil {
		return fmt.Errorf("writing version: %w", err)
	}

	return nil
}

// resultWriter remembers a failed write, so that a handler that ignores the
// error can't make the program report success.
type resultWriter struct {
	io.Writer

	mu  sync.Mutex
	err error
}

func (w *resultWriter) Write(p []byte) (int, error) {
	n, err := w.Writer.Write(p)
	if err != nil {
		w.mu.Lock()
		w.err = cmp.Or(w.err, err)
		w.mu.Unlock()
	}

	return n, err
}

func (w *resultWriter) failure() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.err == nil {
		return nil
	}

	return fmt.Errorf("writing output: %w", w.err)
}
