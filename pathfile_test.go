package sealeye_test

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/sealeyetest"
)

type pathIn struct {
	Where sealeye.Path
}

func pathApp(rules ...sealeye.Rule[sealeye.Path]) *sealeye.App {
	return &sealeye.App{Name: "demo", Commands: sealeye.Commands{
		&sealeye.Command[pathIn, string]{
			Name: "go",
			Input: func(b *sealeye.Binder, in *pathIn) {
				b.Flag(&in.Where, "where", "", "a place", rules...)
			},
			Run: func(_ context.Context, _ *sealeye.IO, in pathIn) (string, error) {
				return string(in.Where), nil
			},
		},
	}}
}

func TestPathRules(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(map[string]string{"/d/f": "x"})

	tests := map[string]struct {
		rule    sealeye.Rule[sealeye.Path]
		path    string
		problem string // empty if the path is accepted
	}{
		"exists, present":      {sealeye.Exists(), "/d/f", ""},
		"exists, directory":    {sealeye.Exists(), "/d", ""},
		"exists, missing":      {sealeye.Exists(), "/nope", "does not exist"},
		"dir, directory":       {sealeye.Dir(), "/d", ""},
		"dir, file":            {sealeye.Dir(), "/d/f", "is not a directory"},
		"dir, missing":         {sealeye.Dir(), "/nope", "does not exist"},
		"notdir, file":         {sealeye.NotDir(), "/d/f", ""},
		"notdir, directory":    {sealeye.NotDir(), "/d", "is a directory"},
		"notdir, missing":      {sealeye.NotDir(), "/nope", "does not exist"},
		"readable, file":       {sealeye.Readable(), "/d/f", ""},
		"readable, missing":    {sealeye.Readable(), "/nope", "does not exist"},
		"relative to the root": {sealeye.Exists(), "d/f", ""},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := sealeyetest.Run(t, pathApp(tt.rule), "go --where "+sealeyetest.Quote(tt.path),
				sealeyetest.WithFiles(files))

			if tt.problem == "" {
				if got.Err != nil || got.Value != tt.path {
					t.Errorf("got value %v and error %v, want %q", got.Value, got.Err, tt.path)
				}

				return
			}

			if got.Err == nil || !strings.Contains(got.Err.Error(), tt.problem) ||
				!strings.Contains(got.Err.Error(), "--where") {
				t.Errorf("got error %v, want one about --where that %s", got.Err, tt.problem)
			}
		})
	}
}

func TestPathWithoutRulesChecksNothing(t *testing.T) {
	t.Parallel()

	got := sealeyetest.Run(t, pathApp(), "go --where /nowhere", sealeyetest.WithFiles(sealeyetest.NewFiles(nil)))
	if got.Err != nil || got.Value != "/nowhere" {
		t.Errorf("got value %v and error %v", got.Value, got.Err)
	}
}

func TestPathRuleChecksEverySource(t *testing.T) {
	t.Parallel()

	app := &sealeye.App{Name: "demo", Commands: sealeye.Commands{
		&sealeye.Command[pathIn, string]{
			Name: "go",
			Input: func(b *sealeye.Binder, in *pathIn) {
				b.Flag(&in.Where, "where", "", "a place", sealeye.Exists()).Env("DEMO_WHERE").Config("where")
			},
			Run: func(context.Context, *sealeye.IO, pathIn) (string, error) { return "", nil },
		},
	}}
	files := sealeyetest.WithFiles(sealeyetest.NewFiles(map[string]string{"/ok": ""}))

	if got := sealeyetest.Run(t, app, "go", sealeyetest.Env("DEMO_WHERE", "/gone"), files); got.Err == nil {
		t.Error("an environment value that does not exist was accepted")
	}

	if got := sealeyetest.Run(t, app, "go", sealeyetest.Env("DEMO_WHERE", "/ok"), files); got.Err != nil {
		t.Errorf("an environment value that exists was refused: %v", got.Err)
	}
}

func TestPathArgsAndLists(t *testing.T) {
	t.Parallel()

	type many struct {
		All []sealeye.Path
	}

	app := &sealeye.App{Name: "demo", Commands: sealeye.Commands{
		&sealeye.Command[many, string]{
			Name: "go",
			Input: func(b *sealeye.Binder, in *many) {
				b.Form(sealeye.Args(&in.All, "paths", sealeye.Exists()))
			},
			Run: func(context.Context, *sealeye.IO, many) (string, error) { return "", nil },
		},
	}}
	files := sealeyetest.WithFiles(sealeyetest.NewFiles(map[string]string{"/a": "", "/b": ""}))

	if got := sealeyetest.Run(t, app, "go /a /b", files); got.Err != nil {
		t.Errorf("existing paths were refused: %v", got.Err)
	}

	if got := sealeyetest.Run(t, app, "go /a /c", files); got.Err == nil || !strings.Contains(got.Err.Error(), "/c") {
		t.Errorf("got error %v, want one naming /c", got.Err)
	}
}

// recording counts the calls that reach it.
type recording struct {
	sealeye.Files

	mu    sync.Mutex
	calls []string
}

func (r *recording) note(call string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.calls = append(r.calls, call)
}

func (r *recording) Open(p string) (fs.File, error) { r.note("open"); return r.Files.Open(p) }
func (r *recording) Stat(p string) (fs.FileInfo, error) {
	r.note("stat")
	return r.Files.Stat(p)
}

func (r *recording) Create(p string, m fs.FileMode) (io.WriteCloser, error) {
	r.note("create")
	return r.Files.Create(p, m)
}

type fileIn struct {
	Src sealeye.File
	Dst sealeye.File
}

func fileApp(run func(*sealeye.IO, fileIn) (string, error)) *sealeye.App {
	return &sealeye.App{Name: "demo", Commands: sealeye.Commands{
		&sealeye.Command[fileIn, string]{
			Name: "copy",
			Input: func(b *sealeye.Binder, in *fileIn) {
				b.Flag(&in.Src, "src", "", "where from")
				b.Flag(&in.Dst, "dst", "", "where to")
			},
			Run: func(_ context.Context, io_ *sealeye.IO, in fileIn) (string, error) { return run(io_, in) },
		},
	}}
}

func copyFile(streams *sealeye.IO, in fileIn) (string, error) {
	r, err := in.Src.Open(streams)
	if err != nil {
		return "", err
	}
	defer r.Close()

	w, err := in.Dst.Create(streams)
	if err != nil {
		return "", err
	}

	if _, err = io.Copy(w, r); err != nil {
		return "", err
	}

	return "", w.Close()
}

func TestFileCopiesBetweenFiles(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(map[string]string{"/in.txt": "hello"})

	got := sealeyetest.Run(t, fileApp(copyFile), "copy --src in.txt --dst /out.txt", sealeyetest.WithFiles(files))
	if got.Err != nil {
		t.Fatal(got.Err)
	}

	if text, ok := files.Read("/out.txt"); !ok || text != "hello" {
		t.Errorf("got %q (found %v), want hello", text, ok)
	}
}

func TestFileDashIsStdinAndStdout(t *testing.T) {
	t.Parallel()

	got := sealeyetest.Run(t, fileApp(copyFile), "copy --src - --dst -",
		sealeyetest.Stdin("piped"), sealeyetest.WithFiles(sealeyetest.NewFiles(nil)))
	if got.Err != nil {
		t.Fatal(got.Err)
	}

	if got.Stdout != "piped" {
		t.Errorf("got stdout %q, want piped", got.Stdout)
	}
}

func TestFileCloseLeavesTheStreamsOpen(t *testing.T) {
	t.Parallel()

	closed := false
	app := fileApp(func(io_ *sealeye.IO, in fileIn) (string, error) {
		r, err := in.Src.Open(io_)
		if err != nil {
			return "", err
		}

		if err = r.Close(); err != nil {
			return "", err
		}

		w, err := in.Dst.Create(io_)
		if err != nil {
			return "", err
		}

		if err = w.Close(); err != nil {
			return "", err
		}

		_, err = io.WriteString(io_.Out, "still open")
		closed = err != nil

		return "", nil
	})

	got := sealeyetest.Run(t, app, "copy --src - --dst -", sealeyetest.Stdin("x"))
	if got.Err != nil || closed || got.Stdout != "still open" {
		t.Errorf("got stdout %q, error %v, closed %v", got.Stdout, got.Err, closed)
	}
}

func TestFileOpenFailureIsAPathError(t *testing.T) {
	t.Parallel()

	got := sealeyetest.Run(t, fileApp(copyFile), "copy --src /missing --dst /out",
		sealeyetest.WithFiles(sealeyetest.NewFiles(nil)))

	if got.Err == nil {
		t.Fatal("opening a missing file succeeded")
	}

	var pathErr *fs.PathError
	if !asPathError(got.Err, &pathErr) {
		t.Errorf("got %T, want a *fs.PathError", got.Err)
	}
}

func TestFileOpensOnlyWhenAsked(t *testing.T) {
	t.Parallel()

	files := &recording{Files: sealeyetest.NewFiles(map[string]string{"/in.txt": "x"})}
	app := fileApp(func(*sealeye.IO, fileIn) (string, error) { return "", nil })

	_, err := app.Resolve(t.Context(), sealeye.Invocation{
		Args:  []string{"copy", "--src", "/in.txt", "--dst", "/out.txt"},
		Files: files,
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(files.calls) != 0 {
		t.Errorf("reading the input reached the files: %v", files.calls)
	}
}

func TestFileDefaultMayBeDash(t *testing.T) {
	t.Parallel()

	type withDefault struct{ Src sealeye.File }

	app := &sealeye.App{Name: "demo", Commands: sealeye.Commands{
		&sealeye.Command[withDefault, string]{
			Name: "cat",
			Input: func(b *sealeye.Binder, in *withDefault) {
				in.Src = "-"
				b.Flag(&in.Src, "src", "", "where from")
			},
			Run: func(_ context.Context, io_ *sealeye.IO, in withDefault) (string, error) {
				r, err := in.Src.Open(io_)
				if err != nil {
					return "", err
				}
				defer r.Close()

				text, err := io.ReadAll(r)

				return string(text), err
			},
		},
	}}

	if got := sealeyetest.Run(t, app, "cat", sealeyetest.Stdin("hi")); got.Err != nil || got.Value != "hi" {
		t.Errorf("got value %v and error %v", got.Value, got.Err)
	}
}

func TestPathAndFileOfferFileNames(t *testing.T) {
	t.Parallel()

	if got := sealeyetest.Complete(t, pathApp(), "go --where "); !got.Files {
		t.Error("a Path flag does not offer file names")
	}

	if got := sealeyetest.Complete(t, fileApp(copyFile), "copy --src "); !got.Files {
		t.Error("a File flag does not offer file names")
	}
}

func TestPathAndFilePlaceholders(t *testing.T) {
	t.Parallel()

	if got := sealeyetest.Run(t, pathApp(), "go --help"); !strings.Contains(got.Stdout, "--where path") {
		t.Errorf("help does not show path:\n%s", got.Stdout)
	}

	if got := sealeyetest.Run(t, fileApp(copyFile), "copy --help"); !strings.Contains(got.Stdout, "--src file") {
		t.Errorf("help does not show file:\n%s", got.Stdout)
	}
}

func TestPathAndFileMapsAreRefused(t *testing.T) {
	t.Parallel()

	type maps struct {
		P map[string]sealeye.Path
	}

	app := &sealeye.App{Name: "demo", Commands: sealeye.Commands{
		&sealeye.Command[maps, string]{
			Name:  "go",
			Input: func(b *sealeye.Binder, in *maps) { b.Flag(&in.P, "p", "", "") },
			Run:   func(context.Context, *sealeye.IO, maps) (string, error) { return "", nil },
		},
	}}

	if errs := app.Check(); len(errs) == 0 || !strings.Contains(errs[0].Error(), "unsupported") {
		t.Errorf("got %v, want an unsupported type", errs)
	}
}

func asPathError(err error, target **fs.PathError) bool { return errors.As(err, target) }

func pathDefaultApp() *sealeye.App {
	type withDefaults struct {
		Where sealeye.Path
		Extra sealeye.Path
	}

	return &sealeye.App{Name: "demo", Commands: sealeye.Commands{
		&sealeye.Command[withDefaults, string]{
			Name: "go",
			Input: func(b *sealeye.Binder, in *withDefaults) {
				in.Where = "/missing"
				in.Extra = "/missing"
				b.Flag(&in.Where, "where", "", "a place", sealeye.Exists()).Env("DEMO_WHERE")
				b.Form(sealeye.Arg(&in.Extra, "extra", sealeye.Exists()).Optional())
			},
			Run: func(context.Context, *sealeye.IO, withDefaults) (string, error) { return "", nil },
		},
	}}
}

func TestPathRuleChecksDefaultsNothingReplaced(t *testing.T) {
	t.Parallel()

	files := sealeyetest.WithFiles(sealeyetest.NewFiles(map[string]string{"/ok": ""}))

	got := sealeyetest.Run(t, pathDefaultApp(), "go /ok", files)
	if got.Err == nil || !strings.Contains(got.Err.Error(), "--where") ||
		!strings.Contains(got.Err.Error(), "(from default)") || !strings.Contains(got.Err.Error(), "does not exist") {
		t.Errorf("a missing flag default was accepted: %v", got.Err)
	}

	got = sealeyetest.Run(t, pathDefaultApp(), "go --where /ok", files)
	if got.Err == nil || !strings.Contains(got.Err.Error(), "extra") {
		t.Errorf("a missing argument default was accepted: %v", got.Err)
	}

	got = sealeyetest.Run(t, pathDefaultApp(), "go", sealeyetest.Env("DEMO_WHERE", "/ok"), files)
	if got.Err == nil || strings.Contains(got.Err.Error(), "--where") {
		t.Errorf("got %v, want only the argument's default refused", got.Err)
	}

	got = sealeyetest.Run(t, pathDefaultApp(), "go --where /ok /ok", files)
	if got.Err != nil {
		t.Errorf("defaults that were replaced were still checked: %v", got.Err)
	}
}

func TestPathChoicesSurviveImplicitFileCompletion(t *testing.T) {
	t.Parallel()

	app := &sealeye.App{Name: "demo", Commands: sealeye.Commands{
		&sealeye.Command[pathIn, string]{
			Name: "go",
			Input: func(b *sealeye.Binder, in *pathIn) {
				b.Flag(&in.Where, "where", "", "a place", sealeye.OneOf[sealeye.Path]("/a", "/b"))
			},
			Run: func(context.Context, *sealeye.IO, pathIn) (string, error) { return "", nil },
		},
	}}

	got := sealeyetest.Complete(t, app, "go --where ")
	if got.Files || !slices.Equal(got.Values, []string{"/a", "/b"}) {
		t.Errorf("got %+v, want the two choices and no file names", got)
	}
}

func TestCompletionLeavesTheFilesAlone(t *testing.T) {
	t.Parallel()

	type two struct {
		Where sealeye.Path
		Name  string
	}

	app := &sealeye.App{Name: "demo", Commands: sealeye.Commands{
		&sealeye.Command[two, string]{
			Name: "go",
			Input: func(b *sealeye.Binder, in *two) {
				b.Flag(&in.Where, "where", "", "a place", sealeye.Exists())
				b.Flag(&in.Name, "name", "", "a name").Suggest(
					func(context.Context, *sealeye.IO) ([]sealeye.Suggestion, error) {
						return []sealeye.Suggestion{{Value: "x"}}, nil
					})
			},
			Run: func(context.Context, *sealeye.IO, two) (string, error) { return "", nil },
		},
	}}

	files := &recording{Files: sealeyetest.NewFiles(map[string]string{"/ok": ""})}

	var out strings.Builder

	app.Invoke(t.Context(), sealeye.Invocation{
		Args:   []string{"__complete", "fish", "go", "--where", "/ok", "--name", ""},
		Files:  files,
		Stdout: &out,
	})

	if len(files.calls) != 0 || !strings.Contains(out.String(), "x") {
		t.Errorf("got files calls %v and output %q, want no calls and the suggestion", files.calls, out.String())
	}
}

func TestPathRuleChecksListAndPointerDefaults(t *testing.T) {
	t.Parallel()

	type shapes struct {
		Many []sealeye.Path
		One  *sealeye.Path
	}

	missing := sealeye.Path("/missing")

	app := &sealeye.App{Name: "demo", Commands: sealeye.Commands{
		&sealeye.Command[shapes, string]{
			Name: "go",
			Input: func(b *sealeye.Binder, in *shapes) {
				in.Many = []sealeye.Path{"/ok", "/missing"}
				in.One = &missing
				b.Flag(&in.Many, "many", "", "places", sealeye.Each(sealeye.Exists()))
				b.Flag(&in.One, "one", "", "a place", sealeye.IfSet(sealeye.Exists()))
			},
			Run: func(context.Context, *sealeye.IO, shapes) (string, error) { return "", nil },
		},
	}}
	files := sealeyetest.WithFiles(sealeyetest.NewFiles(map[string]string{"/ok": ""}))

	got := sealeyetest.Run(t, app, "go", files)
	if got.Err == nil || !strings.Contains(got.Err.Error(), "--many") || !strings.Contains(got.Err.Error(), "--one") {
		t.Errorf("got %v, want both defaults refused", got.Err)
	}

	got = sealeyetest.Run(t, app, "go --many /ok --one /ok", files)
	if got.Err != nil {
		t.Errorf("replaced defaults were still checked: %v", got.Err)
	}
}
