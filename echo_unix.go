//go:build unix

package sealeye

import "golang.org/x/sys/unix"

// hideInput stops the terminal from showing what is typed. Call the returned
// function to show it again. Ctrl+C and end of input keep working, which is why
// this isn't term.ReadPassword: that waits forever at end of input.
func hideInput(fd int) (func(), error) {
	before, err := unix.IoctlGetTermios(fd, readSettings)
	if err != nil {
		return nil, err
	}

	hidden := *before
	hidden.Lflag &^= unix.ECHO | unix.ECHONL

	if err = unix.IoctlSetTermios(fd, writeSettings, &hidden); err != nil {
		return nil, err
	}

	return func() { _ = unix.IoctlSetTermios(fd, writeSettings, before) }, nil
}
