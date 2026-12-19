package sealeye

import "time"

// UI is how an app looks on a terminal. The charmui package has one. It is used
// only where it makes sense: never for output that goes to a file or a pipe.
type UI interface {
	// Frame draws the progress display. It returns lines without a final
	// newline. It must not use the run's [IO].
	Frame(f Frame) string

	// Style colours one piece of text. It is only called when colour is allowed.
	Style(role Role, text string) string
}

// Role is what a piece of text is for.
type Role int

// The roles. Help and messages use all but RoleGood; results may use any.
const (
	RoleHeading Role = iota // a section title in help
	RoleName                // a command, argument or flag
	RoleMuted               // defaults, choices and environment variables
	RoleWarning             // the start of a warning
	RoleError               // the start of an error
	RoleGood                // something that went well
)

// State is how far a task has come.
type State int

// The states of a task.
const (
	StateWaiting State = iota
	StateRunning
	StateDone
	StateFailed
)

// Frame is one picture of the progress display.
type Frame struct {
	Rows    []Row
	Hidden  int           // rows that didn't fit
	Width   int           // columns; no line may be wider
	Color   bool          // whether colour is allowed
	Elapsed time.Duration // since the display appeared, for animation
}

// Row is one task in a [Frame].
type Row struct {
	Label, Detail  string
	State          State
	Current, Total int64 // Total is 0 if it isn't known
	Elapsed        time.Duration
}

// visual reports whether a stream can show more than plain text.
func (s *session) visual(isTerminal bool) bool {
	dumb, _ := s.getenv("TERM")

	return s.app.UI != nil && isTerminal && s.inv.Size != nil && !s.globals.plain && dumb != "dumb"
}

// color reports whether a stream may have colour.
func (s *session) color(isTerminal bool) bool {
	noColor, _ := s.getenv("NO_COLOR")

	return s.visual(isTerminal) && noColor == ""
}

// live reports whether progress may be drawn and redrawn in place.
func (s *session) live() bool { return s.visual(s.inv.StderrTTY) }

// width returns the columns of a stream that is a terminal, or 0 if there is no
// limit or it isn't known.
func (s *session) width(isTerminal bool) int {
	if !isTerminal || s.inv.Size == nil {
		return 0
	}

	width, _ := s.inv.Size()

	return max(width, 0)
}

// styler returns a function that styles text for a stream.
func (s *session) styler(isTerminal bool) func(Role, string) string {
	if s.color(isTerminal) {
		return s.app.UI.Style
	}

	return unstyled
}

func unstyled(_ Role, text string) string { return text }
