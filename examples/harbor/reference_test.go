package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/asphaltbuffet/sealeye/sealeyedoc"
)

// go generate ./examples/harbor, or go test ./examples/harbor -run Reference
// -update, writes the reference in docs/reference. harbor's app is in package
// main, which no program can import, so its test is its generator. An app
// with its definition in a package of its own runs a small program instead.

func TestReferenceIsCurrent(t *testing.T) {
	t.Parallel()

	app := newHarbor()
	asJSON, err := sealeyedoc.JSON(app)
	if err != nil {
		t.Fatal(err)
	}

	asYAML, err := sealeyedoc.YAML(app)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]sealeyedoc.Files{
		"markdown": sealeyedoc.Markdown(app),
		"rest":     sealeyedoc.ReST(app),
		".":        {"harbor.json": asJSON, "harbor.yaml": asYAML},
	}

	for key, files := range want {
		top := key == "." // holds the other two, so it is neither cleaned nor counted
		dir := filepath.Join("docs", "reference", key)

		if *update {
			if err = removeStale(dir, top); err != nil {
				t.Fatal(err)
			}

			if err = files.Write(dir); err != nil {
				t.Fatal(err)
			}
		}

		for name, data := range files {
			got, readErr := os.ReadFile(filepath.Join(dir, name))
			if readErr != nil {
				t.Fatal(readErr)
			}

			if string(got) != string(data) {
				t.Errorf("%s is out of date; run go generate ./examples/harbor", filepath.Join(dir, name))
			}
		}

		entries, readDirErr := os.ReadDir(dir)
		if readDirErr != nil {
			t.Fatal(readDirErr)
		}

		if extra := len(entries) - len(files); extra != 0 && !top {
			t.Errorf("%s has %d files that harbor no longer has; run go generate ./examples/harbor", dir, extra)
		}
	}
}

// removeStale empties dir so that pages of removed commands go, unless it
// holds other directories of the reference.
func removeStale(dir string, top bool) error {
	if top {
		return nil
	}

	return os.RemoveAll(dir)
}
