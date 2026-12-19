package sealeye

import (
	"context"
	"io"
	"strings"
	"time"
	"unicode"
)

// Do runs work while showing label, with a spinner or a progress bar if the app
// has a [UI] and stderr is a terminal, and as plain lines otherwise. It is
// hidden by --quiet and --json.
//
// Do returns work's error, which also decides whether the task is shown as done
// or failed. work runs in the caller's goroutine, and the display is gone by the
// time Do returns. Other output is safe meanwhile: it appears above the display,
// one whole line at a time.
func (s *IO) Do(ctx context.Context, label string, work func(ctx context.Context, task *Task) error) error {
	return s.Tasks(ctx, func(ctx context.Context, list *TaskList) error {
		task := list.Add(label)
		task.Start()

		err := work(ctx, task)
		if err != nil {
			task.Fail("")
		} else {
			task.Done("")
		}

		return err
	})
}

// Tasks is like [IO.Do] for work with several parts, each on its own row. The
// parts may run in parallel.
func (s *IO) Tasks(ctx context.Context, work func(ctx context.Context, list *TaskList) error) error {
	visible := s.Quiet() == 0 && !s.JSON()
	live := visible && s.session.live()
	list := &TaskList{io: s, display: s.session.display, live: live, plain: visible && !live}

	if live {
		list.display.open()
	}

	defer list.close()

	return work(ctx, list)
}

// TaskList is the rows shown by [IO.Tasks].
type TaskList struct {
	io      *IO
	display *display
	live    bool // draw on the terminal
	plain   bool // print a line when a task starts and when it ends
	closed  bool // guarded by display.mu
}

// Add adds a row for work that hasn't started.
func (l *TaskList) Add(label string) *Task {
	t := &Task{list: l, row: Row{Label: oneLine(label)}}

	l.display.mu.Lock()
	defer l.display.mu.Unlock()

	if l.live && !l.closed {
		l.display.tasks = append(l.display.tasks, t)
	}

	return t
}

func (l *TaskList) close() {
	l.display.mu.Lock()
	defer l.display.mu.Unlock()

	l.closed = true
	if l.live {
		l.display.close(l)
	}
}

// Task is one row of progress. Its methods are safe to call from several
// goroutines, and do nothing once the task has ended.
type Task struct {
	list    *TaskList
	started time.Time
	row     Row // guarded by list.display.mu, except for the label
}

var _ io.Writer = (*Task)(nil)

// Start marks a waiting task as running.
func (t *Task) Start() {
	if t.change(func() { t.start() }) {
		t.list.say(t.row.Label)
	}
}

// Done marks the task as finished. detail may add a few words, or be empty.
func (t *Task) Done(detail string) { t.end(StateDone, "done", detail) }

// Fail marks the task as failed. detail may add a few words, or be empty. The
// error itself belongs in what the command returns.
func (t *Task) Fail(detail string) { t.end(StateFailed, "failed", detail) }

// Detail shows a few words about what the task is doing now.
func (t *Task) Detail(text string) { t.change(func() { t.row.Detail = oneLine(text) }) }

// Total sets how much there is to do, which turns the spinner into a bar.
func (t *Task) Total(n int64) { t.change(func() { t.row.Total = n }) }

// Add counts n more as done.
func (t *Task) Add(n int64) { t.change(func() { t.row.Current += n }) }

// Write counts len(p) more as done, so that a task can follow a copy:
//
//	io.Copy(file, io.TeeReader(body, task))
func (t *Task) Write(p []byte) (int, error) {
	t.Add(int64(len(p)))

	return len(p), nil
}

// change edits the row unless the task is over. It reports whether that started
// the task.
func (t *Task) change(edit func()) bool {
	mu := &t.list.display.mu

	mu.Lock()
	defer mu.Unlock()

	if t.list.closed || t.row.State >= StateDone {
		return false
	}

	waiting := t.row.State == StateWaiting

	edit()

	return waiting && t.row.State != StateWaiting
}

func (t *Task) start() {
	if t.row.State == StateWaiting {
		t.row.State, t.started = StateRunning, time.Now()
	}
}

func (t *Task) end(state State, word, detail string) {
	ended := false
	detail = oneLine(detail)

	started := t.change(func() {
		t.start()
		t.row.State, t.row.Detail, t.row.Elapsed = state, detail, time.Since(t.started)
		ended = true
	})
	if !ended {
		return
	}

	if detail != "" {
		word += " (" + detail + ")"
	}

	line := t.row.Label + ": " + word
	if started {
		line = t.row.Label + "\n" + line
	}

	t.list.say(line)
}

// say prints progress as plain text. The lock must be free.
func (l *TaskList) say(line string) {
	if l.plain {
		_, _ = io.WriteString(l.io.Err, line+"\n") // there is nowhere to report this
	}
}

// oneLine replaces line breaks and other control characters with spaces.
func oneLine(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}

		return r
	}, text)
}
