//go:build !unix && !windows

package sealeye

import "errors"

func hideInput(int) (func(), error) {
	return nil, errors.New("hiding input is not supported on this system")
}
