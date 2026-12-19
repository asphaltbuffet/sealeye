//go:build !windows

package sealeye

// enableEscapes reports whether the terminal understands the codes that move
// the cursor and set colours. TERM says so if it doesn't.
func enableEscapes(int) bool { return true }
