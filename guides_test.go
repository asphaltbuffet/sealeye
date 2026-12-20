package sealeye_test

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

// The README and the guide for Cobra users show the programs in example_test.go.
// A Go block after the comment "hello" must appear in that file, and a console
// block after it must be what the program prints. After "hello struct" it is the
// program whose result is a struct.
func TestGuidesShowTheExample(t *testing.T) {
	t.Parallel()

	source := readText(t, "example_test.go")
	block := regexp.MustCompile("(?s)<!-- (hello|hello struct) -->\n```(\\w+)\n(.*?)```")
	apps := map[string]func() *sealeye.App{"hello": newHello, "hello struct": newHelloStruct}

	for page, languages := range map[string][]string{
		"README.md":     {"go", "console"},
		"docs/cobra.md": {"go"},
	} {
		seen := map[string]bool{}

		for _, found := range block.FindAllStringSubmatch(readText(t, page), -1) {
			newApp, language, text := apps[found[1]], found[2], found[3]
			seen[language] = true

			if language == "console" {
				checkConsole(t, page, newApp(), text)
			} else if !strings.Contains(source, text) {
				t.Errorf("%s: example_test.go doesn't contain:\n%s", page, text)
			}
		}

		for _, language := range languages {
			if !seen[language] {
				t.Errorf("%s has no %s block from the example", page, language)
			}
		}
	}
}

func checkConsole(t *testing.T, page string, app *sealeye.App, text string) {
	t.Helper()

	for _, part := range strings.Split("\n"+text, "\n$ hello ")[1:] {
		line, want, _ := strings.Cut(part, "\n")

		var got bytes.Buffer

		app.Invoke(t.Context(), sealeye.Invocation{
			Args: strings.Fields(line), Stdout: &got, Stderr: &got,
		})

		if strings.TrimSpace(got.String()) != strings.TrimSpace(want) {
			t.Errorf("%s: hello %s prints:\n%s\nthe page says:\n%s", page, line, got.String(), want)
		}
	}
}

// Links between the README and the guides must lead to a file, and to a heading
// if they name one.
func TestGuideLinks(t *testing.T) {
	t.Parallel()

	pages, err := filepath.Glob("docs/*.md")
	if err != nil || len(pages) == 0 {
		t.Fatalf("no guides: %v", err)
	}

	link := regexp.MustCompile(`\]\(([^)\s]+)\)`)

	for _, page := range append(pages, "README.md", "examples/harbor/README.md") {
		for _, found := range link.FindAllStringSubmatch(withoutCode(readText(t, page)), -1) {
			if strings.Contains(found[1], "://") {
				continue
			}

			name, anchor, _ := strings.Cut(found[1], "#")

			target := page
			if name != "" {
				target = filepath.Join(filepath.Dir(page), filepath.FromSlash(name))
			}

			if _, statErr := os.Stat(target); statErr != nil {
				t.Errorf("%s: broken link %s", page, found[1])
			} else if anchor != "" && !anchors(readText(t, target))[anchor] {
				t.Errorf("%s: no heading for the link %s", page, found[1])
			}
		}
	}
}

// anchors returns the names that GitHub gives to a page's headings.
func anchors(page string) map[string]bool {
	names := map[string]bool{}
	dropped := regexp.MustCompile(`[^\p{L}\p{N} _-]`)

	for _, found := range regexp.MustCompile(`(?m)^#+ (.+)$`).FindAllStringSubmatch(withoutCode(page), -1) {
		name := dropped.ReplaceAllString(strings.ToLower(found[1]), "")
		names[strings.ReplaceAll(name, " ", "-")] = true
	}

	return names
}

func withoutCode(page string) string {
	return regexp.MustCompile("(?ms)^```.*?^```$").ReplaceAllString(page, "")
}

func readText(t *testing.T, name string) string {
	t.Helper()

	text, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}

	return string(text)
}
