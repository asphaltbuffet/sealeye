// Command versionapp checks that linker flags reach --version.
package main

import (
	"context"
	"os"

	"github.com/asphaltbuffet/sealeye"
)

func main() {
	app := &sealeye.App{Name: "versionapp"}
	os.Exit(app.Invoke(context.Background(), sealeye.Invocation{
		Args: os.Args[1:], Stdout: os.Stdout, Stderr: os.Stderr,
	}).Code)
}
