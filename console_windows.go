package sealeye

import "golang.org/x/sys/windows"

// enableEscapes makes a Windows console understand the codes that move the
// cursor and set colours. It reports whether it does.
func enableEscapes(fd int) bool {
	console := windows.Handle(fd)

	var mode uint32
	if err := windows.GetConsoleMode(console, &mode); err != nil {
		return false
	}

	return windows.SetConsoleMode(console, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
}
