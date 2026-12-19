package sealeye

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"
)

// redrawInterval is the time between pictures. The first one waits this long
// too, so that quick work doesn't flicker.
const redrawInterval = 100 * time.Millisecond

// The size of a terminal that doesn't tell.
const (
	defaultWidth  = 80
	defaultHeight = 24
)

// keyWidth is the room left for the ^C that a terminal shows at the cursor. If
// it wrapped, the picture could no longer be erased.
const keyWidth = 2

// The cursor would sit at the end of the last row, so it is hidden meanwhile.
const (
	hideCursor = "\x1b[?25l"
	showCursor = "\x1b[?25h"
)

// display is what one run shows on the terminal. Its lock also guards the tasks
// and every write to stderr, so that lines from several goroutines stay whole.
type display struct {
	session *session
	out     io.Writer // stderr

	mu      sync.Mutex
	lists   int           // open task lists; the display is on while there are any
	tasks   []*Task       // in the order they were added
	since   time.Time     // when the display was turned on
	stop    chan struct{} // ends the timer
	drawn   int           // lines of the last picture, 0 if there is none
	paused  int           // open prompts; nothing is drawn while there are any
	midLine bool          // other output left the cursor in the middle of a line
	hidden  bool          // the cursor is hidden
	writers []*displayWriter
}

// share returns a writer for a stream that goes to the same terminal.
func (d *display) share(out io.Writer) io.Writer {
	w := &displayWriter{display: d, out: out}
	d.writers = append(d.writers, w)

	return w
}

// open turns the display on for one more list.
func (d *display) open() {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.lists++
	if d.lists == 1 {
		d.since, d.stop = time.Now(), make(chan struct{})

		go d.run(d.stop)
	}
}

// close removes a list's rows, and turns the display off after the last list.
// The caller holds the lock.
func (d *display) close(list *TaskList) {
	d.tasks = slices.DeleteFunc(d.tasks, func(t *Task) bool { return t.list == list })

	d.lists--
	if d.lists == 0 {
		close(d.stop)
		d.clear()
		d.showCursor()

		if d.paused == 0 { // otherwise resume does it
			d.release()
		}
	} else if d.drawn > 0 {
		d.draw()
	}
}

func (d *display) run(stop <-chan struct{}) {
	ticker := time.NewTicker(redrawInterval)
	defer ticker.Stop()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
		}

		d.mu.Lock()

		select {
		case <-stop: // turned off while this waited for the lock
		default:
			d.draw()
		}

		d.mu.Unlock()
	}
}

// pause makes room for a prompt.
func (d *display) pause() {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.paused++
	d.clear()
	d.showCursor()
	d.release()
}

// resume ends a pause and writes what other goroutines printed meanwhile.
// answered says whether someone typed a line, which leaves the cursor on a new
// one.
func (d *display) resume(answered bool) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if answered {
		d.midLine = false
	}

	d.paused--
	if d.paused > 0 {
		return
	}

	waiting := slices.ContainsFunc(d.writers, func(w *displayWriter) bool { return len(w.held) > 0 })
	if waiting && d.midLine {
		_, _ = io.WriteString(d.out, "\n") // the question was not answered
		d.midLine = false
	}

	d.release()
}

// abandon removes the display for good, because the program is about to exit. It
// doesn't wait long for the lock, which a write to a stopped terminal may hold.
func (d *display) abandon() {
	const (
		tries = 10
		pause = 10 * time.Millisecond
	)

	for range tries {
		if d.mu.TryLock() { // and keep it, so that nothing is drawn again
			d.clear()
			d.showCursor()

			return
		}

		time.Sleep(pause)
	}
}

// draw replaces the last picture with a new one, in a single write.
func (d *display) draw() {
	if d.paused > 0 {
		return
	}

	lines := d.picture()
	text := d.replace(lines)
	d.drawn = len(lines)

	if d.midLine && len(lines) > 0 {
		text = "\n" + text
		d.midLine = false
	}

	if !d.hidden && len(lines) > 0 {
		text = hideCursor + text
		d.hidden = true
	}

	if text != "" {
		_, _ = io.WriteString(d.out, text) // progress is not worth failing for
	}
}

func (d *display) clear() {
	if d.drawn > 0 {
		_, _ = io.WriteString(d.out, d.replace(nil))
		d.drawn = 0
	}
}

// showCursor undoes what draw did to the cursor. Writing a line above the picture
// doesn't need it, because the picture comes back at once.
func (d *display) showCursor() {
	if d.hidden {
		_, _ = io.WriteString(d.out, showCursor)
		d.hidden = false
	}
}

// replace returns the text that puts lines where the last picture is, and leaves
// the cursor on the last of them. It erases one line at a time. Erasing the rest
// of the screen at once would be shorter, but tmux copies the screen to its
// history when a program does that in the top left corner.
func (d *display) replace(lines []string) string {
	var text strings.Builder

	if d.drawn > 0 {
		text.WriteString("\r" + up(d.drawn-1))
	}

	total := max(len(lines), d.drawn)

	for i := range total {
		if i > 0 {
			text.WriteByte('\n')
		}

		text.WriteString("\x1b[K")

		if i < len(lines) {
			text.WriteString(lines[i])
		}
	}

	text.WriteString(up(total - max(len(lines), 1)))

	return text.String()
}

func up(lines int) string {
	if lines <= 0 {
		return ""
	}

	return fmt.Sprintf("\x1b[%dA", lines)
}

func (d *display) picture() []string {
	if len(d.tasks) == 0 {
		return nil
	}

	width, height := d.session.inv.Size()
	if width <= 0 || height <= 0 {
		width, height = defaultWidth, defaultHeight
	}

	// A picture as tall as the terminal would scroll, and couldn't be erased.
	limit := max(height-1, 1)
	rows, hidden := d.rows(limit)

	text := d.session.app.UI.Frame(Frame{
		Rows: rows, Hidden: hidden, Width: max(width-keyWidth, 1),
		Color: d.session.color(d.session.inv.StderrTTY), Elapsed: time.Since(d.since),
	})
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")

	return lines[:min(len(lines), limit)]
}

// rows returns the rows to show and how many don't fit. If some don't, those
// that still have work to do come first.
func (d *display) rows(limit int) ([]Row, int) {
	tasks, hidden := d.tasks, 0

	if len(tasks) > limit {
		tasks = slices.Clone(tasks)
		slices.SortStableFunc(tasks, func(a, b *Task) int { return a.row.State.urgency() - b.row.State.urgency() })

		shown := max(limit-1, 1) // one line says how many are hidden
		tasks, hidden = tasks[:shown], len(tasks)-shown
	}

	rows := make([]Row, len(tasks))
	for i, t := range tasks {
		rows[i] = t.row
		if t.row.State == StateRunning {
			rows[i].Elapsed = time.Since(t.started)
		}
	}

	return rows, hidden
}

// urgency orders states for a display that can't show every row.
func (s State) urgency() int {
	switch s {
	case StateRunning:
		return 0
	case StateWaiting:
		return 1
	case StateDone, StateFailed:
	}

	return 2 //nolint:mnd // after the other two
}

// displayWriter writes to a stream that the display shares. While the display is
// on, it writes whole lines above it and holds the rest back. During a prompt it
// holds everything back.
type displayWriter struct {
	display *display
	out     io.Writer
	held    []byte
}

func (w *displayWriter) Write(p []byte) (int, error) {
	d := w.display

	d.mu.Lock()
	defer d.mu.Unlock()

	if d.lists == 0 && d.paused == 0 {
		return w.put(p)
	}

	end := bytes.LastIndexByte(p, '\n') + 1
	if end == 0 || d.paused > 0 {
		w.held = append(w.held, p...)

		return len(p), nil
	}

	lines := append(w.held, p[:end]...) //nolint:gocritic // held is replaced below
	w.held = bytes.Clone(p[end:])
	visible := d.drawn > 0

	d.clear()

	_, err := w.put(lines)

	if visible {
		d.draw()
	}

	if err != nil {
		return 0, err
	}

	return len(p), nil
}

// direct writes without waiting for a prompt to end.
func (w *displayWriter) direct(text string) {
	w.display.mu.Lock()
	defer w.display.mu.Unlock()

	_, _ = w.put([]byte(text))
}

func (w *displayWriter) put(p []byte) (int, error) {
	n, err := w.out.Write(p)
	if n > 0 {
		w.display.midLine = p[n-1] != '\n'
	}

	return n, err
}

// release writes what was held back.
func (d *display) release() {
	for _, w := range d.writers {
		if len(w.held) > 0 {
			_, _ = w.put(w.held) // a resultWriter below remembers the error
			w.held = nil
		}
	}
}
