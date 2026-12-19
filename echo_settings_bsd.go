//go:build darwin || dragonfly || freebsd || netbsd || openbsd

package sealeye

import "golang.org/x/sys/unix"

const (
	readSettings  = unix.TIOCGETA
	writeSettings = unix.TIOCSETA
)
