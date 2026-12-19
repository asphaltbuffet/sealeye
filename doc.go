// Package sealeye builds command-line tools whose commands are easy to test.
//
// A [Command] declares its flags and arguments next to the typed input they
// fill, and returns a typed result. An [App] holds the commands. [Main] runs
// an app as a program; the sealeyetest package runs it in a test.
package sealeye
