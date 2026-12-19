// Command versionapp checks that linker flags reach --version.
package main

import "github.com/asphaltbuffet/sealeye"

func main() {
	sealeye.Main(&sealeye.App{Name: "versionapp"})
}
