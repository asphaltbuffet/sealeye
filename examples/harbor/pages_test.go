package main

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

// go test ./examples/harbor -run Help -update accepts changed help pages.
var update = flag.Bool("update", false, "rewrite the files in testdata/help")

func TestHelpPages(t *testing.T) {
	t.Parallel()

	for _, page := range newHarbor().Pages() {
		var got strings.Builder
		if err := sealeye.WriteHelp(&got, page); err != nil {
			t.Fatal(err)
		}

		path := filepath.Join("testdata", "help", strings.ReplaceAll(page.Path, " ", "-")+".txt")

		if *update {
			if err := os.WriteFile(path, []byte(got.String()), 0o600); err != nil {
				t.Fatal(err)
			}
		}

		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		if got.String() != string(want) {
			t.Errorf("the help page of %q changed:\n%s", page.Path, got.String())
		}
	}
}
