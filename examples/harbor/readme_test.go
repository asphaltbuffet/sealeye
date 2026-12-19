package main

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/asphaltbuffet/sealeye"
)

// The README quotes this program. A Go block after the comment
// "harbor: FILE.go" must appear in that file, and a console block after the
// comment "harbor" must be what the program prints.
func TestReadme(t *testing.T) {
	t.Parallel()

	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}

	block := regexp.MustCompile("(?s)<!-- harbor(?:: (\\S+))? -->\n```(\\w+)\n(.*?)```")

	seen := map[string]int{}

	for _, found := range block.FindAllStringSubmatch(string(readme), -1) {
		file, language, text := found[1], found[2], found[3]
		seen[language]++

		if language == "go" {
			checkSnippet(t, file, text)
		} else {
			checkSession(t, text)
		}
	}

	if marks := strings.Count(string(readme), "<!-- harbor"); seen["go"] == 0 || seen["console"] == 0 ||
		seen["go"]+seen["console"] != marks {
		t.Errorf("found the blocks %v for %d marks", seen, marks)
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
				t.Errorf("harbor %s prints:\n%s\nthe README says:\n%s", line, got.String(), want)
			}
		})
	}
}
