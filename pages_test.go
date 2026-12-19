package sealeye_test

import "testing"

func TestPagesCoversEveryCommand(t *testing.T) {
	t.Parallel()

	app := newTestApp()
	app.Commands = append(app.Commands, fullApp().Commands...)

	want := []struct {
		path   string
		hidden bool
	}{{"demo", false}, {"demo add", false}, {"demo add aoc", false}, {"demo full", false}, {"demo ghost", true}, {"demo completion", false}, {"demo man", true}}

	pages := app.Pages()
	if len(pages) != len(want) {
		t.Fatalf("got %d pages, want %d", len(pages), len(want))
	}

	for i, w := range want {
		if pages[i].Path != w.path || pages[i].Hidden != w.hidden {
			t.Errorf("page %d is %s, hidden %v", i, pages[i].Path, pages[i].Hidden)
		}
	}
}
