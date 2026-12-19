//go:build linux || solaris || aix

package sealeye

import "golang.org/x/sys/unix"

const (
	readSettings  = unix.TCGETS
	writeSettings = unix.TCSETS
)
