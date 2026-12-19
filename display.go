package sealeye

import (
	"io"
	"sync"
)

// display is what one run shows on the terminal. Its lock also guards the tasks
// and every write to stderr, so that lines from several goroutines stay whole.
type display struct {
	mu sync.Mutex
}

// displayWriter writes to a stream that the display shares.
type displayWriter struct {
	display *display
	out     io.Writer
}

func (w *displayWriter) Write(p []byte) (int, error) {
	w.display.mu.Lock()
	defer w.display.mu.Unlock()

	return w.out.Write(p)
}
