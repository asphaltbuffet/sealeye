package sealeye

import "golang.org/x/sys/windows"

// hideInput stops the console from showing what is typed. Call the returned
// function to show it again.
func hideInput(fd int) (func(), error) {
	console := windows.Handle(fd)

	var before uint32
	if err := windows.GetConsoleMode(console, &before); err != nil {
		return nil, err
	}

	if err := windows.SetConsoleMode(console, before&^windows.ENABLE_ECHO_INPUT); err != nil {
		return nil, err
	}

	return func() { _ = windows.SetConsoleMode(console, before) }, nil
}
