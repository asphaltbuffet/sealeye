package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/asphaltbuffet/sealeye"
)

// The README and the guides quote this program. A Go block after the comment
// "harbor: FILE.go" must appear in that file, and a console block after the
// comment "harbor" must be what the program prints.
func TestGuides(t *testing.T) {
	t.Parallel()

	pages, err := filepath.Glob("../../docs/*.md")
	if err != nil {
		t.Fatal(err)
	}

	block := regexp.MustCompile("(?s)<!-- harbor(?:: (\\S+))? -->\n```(\\w+)\n(.*?)```")
	seen := map[string]int{}

	for _, name := range append(pages, "../../README.md", "README.md") {
		page, readErr := os.ReadFile(name)
		if readErr != nil {
			t.Fatal(readErr)
		}

		blocks := block.FindAllStringSubmatch(string(page), -1)
		if marks := strings.Count(string(page), "<!-- harbor"); len(blocks) != marks {
			t.Errorf("%s: found %d blocks for %d marks", name, len(blocks), marks)
		}

		for _, found := range blocks {
			file, language, text := found[1], found[2], found[3]
			seen[language]++

			switch language {
			case "go":
				checkSnippet(t, file, text)
			case "console":
				checkSession(t, text)
			default:
				t.Errorf("%s: can't check a %s block", name, language)
			}
		}
	}

	if seen["go"] == 0 || seen["console"] == 0 {
		t.Errorf("found only the blocks %v", seen)
	}
}

func checkSnippet(t *testing.T, file, snippet string) {
	t.Helper()

	source, err := os.ReadFile(file)
	if err != nil {
		t.Error(err)
	} else if !strings.Contains(unindent(string(source)), unindent(snippet)) {
		t.Errorf("%s doesn't contain:\n%s", file, snippet)
	}
}

func unindent(code string) string {
	return regexp.MustCompile(`(?m)^\t+`).ReplaceAllString(code, "")
}

// checkSession runs each line that starts with "$ harbor" and compares what
// follows it. The fake clock makes progress instant.
func checkSession(t *testing.T, session string) {
	t.Helper()

	for _, part := range strings.Split("\n"+session, "\n$ harbor ")[1:] {
		line, want, _ := strings.Cut(part, "\n")

		synctest.Test(t, func(t *testing.T) {
			var got bytes.Buffer

			newHarbor().Invoke(t.Context(), sealeye.Invocation{
				Args: strings.Fields(line), Stdout: &got, Stderr: &got,
			})

			if strings.TrimSpace(got.String()) != strings.TrimSpace(want) {
				t.Errorf("harbor %s prints:\n%s\nthe page says:\n%s", line, got.String(), want)
			}
		})
	}
}
