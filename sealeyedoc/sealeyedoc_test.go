package sealeyedoc_test

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/sealeyedoc"
)

// go test ./sealeyedoc -update accepts changed documentation in testdata.
var update = flag.Bool("update", false, "rewrite the files in testdata")

type none struct{}

type addInput struct {
	Name  string
	Tags  []string
	Force bool
	Quiet bool
	Debug bool
	Log   string
}

type Shared struct{ Dir string }

type innerInput struct{ Shared }

func testApp() *sealeye.App {
	add := &sealeye.Command[addInput, sealeye.None]{
		Name:       "add",
		Aliases:    []string{"a"},
		Short:      "add *one* | <two> & `three`",
		Long:       "Adds things.\n\n# Not a heading\n- not a list\n\nExample:\n  demo add x --force\n\nDone.",
		Examples:   []string{"add thing --tag a"},
		Deprecated: "use put",
		Input: func(b *sealeye.Binder, in *addInput) {
			b.Form(sealeye.Arg(&in.Name, "name").Help("what to add"))
			b.Flag(&in.Tags, "tag", "t", "a tag | with *marks*").Env("DEMO_TAG")
			b.Flag(&in.Force, "force", "f", "overwrite").Negatable()
			b.Flag(&in.Quiet, "hush", "", "less output")
			b.Flag(&in.Debug, "secret", "", "not shown").Hidden()
			b.Flag(&in.Log, "log", "", "where", sealeye.OneOf("a", "b")).Required()
			b.Exclusive("force", "hush")
			b.Together("tag", "log")
			b.AtLeastOne("force", "tag")
		},
		Run: func(context.Context, *sealeye.IO, addInput) (sealeye.None, error) { return sealeye.None{}, nil },
	}
	hidden := &sealeye.Command[none, sealeye.None]{
		Name: "sneaky", Short: "not for you", Hidden: true,
		Run: func(context.Context, *sealeye.IO, none) (sealeye.None, error) { return sealeye.None{}, nil },
	}
	inner := &sealeye.Command[innerInput, sealeye.None]{
		Name: "inner", Short: "uses the shared flag",
		Input: func(*sealeye.Binder, *innerInput) {},
		Run:   func(context.Context, *sealeye.IO, innerInput) (sealeye.None, error) { return sealeye.None{}, nil },
	}

	return &sealeye.App{
		Name:  "demo",
		Short: "a demonstration",
		Commands: sealeye.Commands{
			sealeye.Section("Things", add, hidden),
			&sealeye.Group{
				Name: "grp", Short: "a group",
				Shared: sealeye.Share(func(b *sealeye.Binder, in *Shared) {
					b.Flag(&in.Dir, "dir", "d", "the directory")
				}),
				Commands: sealeye.Commands{inner},
			},
		},
	}
}

func golden(t *testing.T, path string, got []byte) {
	t.Helper()

	path = filepath.Join("testdata", path)

	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(got, want) {
		t.Errorf("%s differs; run the tests with -update to accept it\n got:\n%s", path, got)
	}
}

func goldenFiles(t *testing.T, dir string, files sealeyedoc.Files) {
	t.Helper()

	for _, name := range slices.Sorted(maps.Keys(files)) {
		golden(t, filepath.Join(dir, name), files[name])
	}

	if *update {
		return
	}

	entries, err := os.ReadDir(filepath.Join("testdata", dir))
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != len(files) {
		t.Errorf("testdata/%s has %d files, the output has %d", dir, len(entries), len(files))
	}
}

func TestMarkdown(t *testing.T) {
	t.Parallel()

	files := sealeyedoc.Markdown(testApp())
	goldenFiles(t, "markdown", files)
	assertLinksResolve(t, files, ".md")
}

func TestReST(t *testing.T) {
	t.Parallel()

	files := sealeyedoc.ReST(testApp())
	goldenFiles(t, "rest", files)
	assertLinksResolve(t, files, ".rst")
}

func TestJSON(t *testing.T) {
	t.Parallel()

	got, err := sealeyedoc.JSON(testApp())
	if err != nil {
		t.Fatal(err)
	}

	golden(t, "demo.json", got)
}

func TestYAML(t *testing.T) {
	t.Parallel()

	got, err := sealeyedoc.YAML(testApp())
	if err != nil {
		t.Fatal(err)
	}

	golden(t, "demo.yaml", got)
}

func TestYAMLAndJSONDescribeTheSameThing(t *testing.T) {
	t.Parallel()

	j, err := sealeyedoc.JSON(testApp())
	if err != nil {
		t.Fatal(err)
	}

	y, err := sealeyedoc.YAML(testApp())
	if err != nil {
		t.Fatal(err)
	}

	var fromJSON, fromYAML any
	if err = json.Unmarshal(j, &fromJSON); err != nil {
		t.Fatal(err)
	}

	if err = yaml.Unmarshal(y, &fromYAML); err != nil {
		t.Fatalf("the YAML doesn't parse: %v\n%s", err, y)
	}

	if !reflect.DeepEqual(fromJSON, fromYAML) {
		t.Errorf("JSON and YAML differ\nJSON: %v\nYAML: %v", fromJSON, fromYAML)
	}
}

func TestHiddenThingsAreLeftOut(t *testing.T) {
	t.Parallel()

	app := testApp()
	j, _ := sealeyedoc.JSON(app)
	y, _ := sealeyedoc.YAML(app)
	all := []string{string(j), string(y)}

	for _, files := range []sealeyedoc.Files{sealeyedoc.Markdown(app), sealeyedoc.ReST(app)} {
		for name, data := range files {
			all = append(all, name, string(data))
		}
	}

	for _, text := range all {
		for _, secret := range []string{"sneaky", "not for you", "secret", "not shown"} {
			if strings.Contains(text, secret) {
				t.Errorf("%q is in the output:\n%s", secret, text)
			}
		}
	}
}

func TestOutputIsTheSameEveryTime(t *testing.T) {
	t.Parallel()

	a, _ := sealeyedoc.JSON(testApp())
	b, _ := sealeyedoc.JSON(testApp())

	if !bytes.Equal(a, b) {
		t.Error("two runs differ")
	}

	if !reflect.DeepEqual(sealeyedoc.Markdown(testApp()), sealeyedoc.Markdown(testApp())) {
		t.Error("two Markdown runs differ")
	}
}

func TestWriteMakesTheFiles(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "docs")
	files := sealeyedoc.Markdown(testApp())

	if err := files.Write(dir); err != nil {
		t.Fatal(err)
	}

	for name, want := range files {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestWriteRefusesAPathOutsideTheDirectory(t *testing.T) {
	t.Parallel()

	files := sealeyedoc.Files{"../escape.md": []byte("x")}
	if err := files.Write(t.TempDir()); err == nil {
		t.Error("no error")
	}
}

// assertLinksResolve checks that every link between pages leads to a page.
func assertLinksResolve(t *testing.T, files sealeyedoc.Files, ext string) {
	t.Helper()

	for name, data := range files {
		if !strings.HasSuffix(name, ext) {
			t.Errorf("%s doesn't end in %s", name, ext)
		}

		for line := range strings.SplitSeq(string(data), "\n") {
			for _, target := range linkTargets(line, ext) {
				if _, ok := files[target]; !ok {
					t.Errorf("%s links to %s, which doesn't exist", name, target)
				}
			}
		}
	}
}

func linkTargets(line, ext string) []string {
	var targets []string

	if ext == ".md" {
		for rest := line; ; {
			_, after, ok := strings.Cut(rest, "](")
			if !ok {
				return targets
			}

			target, remainder, _ := strings.Cut(after, ")")
			targets, rest = append(targets, target), remainder
		}
	}

	for rest := line; ; {
		_, after, ok := strings.Cut(rest, ":doc:`")
		if !ok {
			return targets
		}

		body, remainder, _ := strings.Cut(after, "`")
		_, target, _ := strings.Cut(body, "<")
		targets, rest = append(targets, strings.TrimSuffix(target, ">")+ext), remainder
	}
}

type edgeInput struct{ Pad string }

// edgeApp holds text that formats can get wrong.
func edgeApp() *sealeye.App {
	edge := &sealeye.Command[edgeInput, sealeye.None]{
		Name:     "edge",
		Short:    "next\u0085line del\u007f end",
		Examples: []string{"edge one\ntwo --more"},
		Input: func(b *sealeye.Binder, in *edgeInput) {
			in.Pad = "  x  "
			b.Flag(&in.Pad, "pad", "", "padded", sealeye.OneOf("  x  ", "y", "a\nb"))
		},
		Run: func(context.Context, *sealeye.IO, edgeInput) (sealeye.None, error) { return sealeye.None{}, nil },
	}

	return &sealeye.App{Name: "demo", Short: "edges", Commands: sealeye.Commands{edge}}
}

func TestMarkdownKeepsPaddingOfValues(t *testing.T) {
	t.Parallel()

	got := string(sealeyedoc.Markdown(edgeApp())["demo_edge.md"])
	if !strings.Contains(got, "Default: `   x   `") {
		t.Errorf("the default lost its spaces:\n%s", got)
	}
}

func TestReSTKeepsPaddingOfValues(t *testing.T) {
	t.Parallel()

	got := string(sealeyedoc.ReST(edgeApp())["demo_edge.rst"])
	if !strings.Contains(got, "Default: ``\"  x  \"``") {
		t.Errorf("the default lost its spaces:\n%s", got)
	}
}

func TestReSTIndentsEveryLineOfALiteralBlock(t *testing.T) {
	t.Parallel()

	got := string(sealeyedoc.ReST(edgeApp())["demo_edge.rst"])
	if !strings.Contains(got, "    demo edge one\n    two --more") {
		t.Errorf("a line left the literal block:\n%s", got)
	}
}

func TestYAMLKeepsTextAndLeavesOutEmptyLists(t *testing.T) {
	t.Parallel()

	j, err := sealeyedoc.JSON(edgeApp())
	if err != nil {
		t.Fatal(err)
	}

	y, err := sealeyedoc.YAML(edgeApp())
	if err != nil {
		t.Fatal(err)
	}

	var fromJSON, fromYAML any
	if err = json.Unmarshal(j, &fromJSON); err != nil {
		t.Fatal(err)
	}

	if err = yaml.Unmarshal(y, &fromYAML); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(fromJSON, fromYAML) {
		t.Errorf("JSON and YAML differ\nJSON: %v\nYAML: %v", fromJSON, fromYAML)
	}
}

func TestValuesWithNewlinesAreWrittenQuoted(t *testing.T) {
	t.Parallel()

	app := edgeApp()
	if got := string(sealeyedoc.Markdown(app)["demo_edge.md"]); !strings.Contains(got, "`\"a\\nb\"`") {
		t.Errorf("Markdown changed the newline:\n%s", got)
	}

	if got := string(sealeyedoc.ReST(app)["demo_edge.rst"]); !strings.Contains(got, "``\"a\\nb\"``") {
		t.Errorf("ReST changed the newline:\n%s", got)
	}
}
