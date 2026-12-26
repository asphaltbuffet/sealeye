package sealeyetest_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/sealeyetest"
)

type none = sealeye.None

// reader is an app whose one command returns the text of the file it is given.
func reader() *sealeye.App {
	return &sealeye.App{Name: "demo", Commands: sealeye.Commands{
		&sealeye.Command[none, string]{
			Name: "cat",
			Run: func(_ context.Context, io_ *sealeye.IO, _ none) (string, error) {
				f, err := io_.Files.Open("config.toml")
				if err != nil {
					return "", err
				}
				defer f.Close()

				text, err := io.ReadAll(f)

				return string(text), err
			},
		},
	}}
}

func TestFilesOpenResolvesRelativePathsAgainstRoot(t *testing.T) {
	t.Parallel()

	got := sealeyetest.Run(t, reader(), "cat",
		sealeyetest.WithFiles(sealeyetest.NewFiles(map[string]string{"/config.toml": "hello"})))

	if got.Err != nil || got.Value != "hello" {
		t.Errorf("got value %v and error %v, want hello", got.Value, got.Err)
	}
}

func TestFilesErrorNamesTheAbsolutePath(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(nil)

	_, err := files.Open("/missing.toml")

	var pathErr *fs.PathError
	if !errors.As(err, &pathErr) || pathErr.Path != filepath.FromSlash("/missing.toml") ||
		!errors.Is(err, fs.ErrNotExist) {
		t.Errorf("got %#v, want a *fs.PathError for /missing.toml wrapping fs.ErrNotExist", err)
	}
}

func write(t *testing.T, files sealeye.Files, path, text string) {
	t.Helper()

	w, err := files.Create(path, 0o640)
	if err != nil {
		t.Fatalf("Create %s: %v", path, err)
	}

	if _, err = io.WriteString(w, text); err != nil {
		t.Fatal(err)
	}

	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
}

// openDir opens a directory that the test means to list.
func openDir(t *testing.T, files sealeye.Files, path string) fs.ReadDirFile {
	t.Helper()

	f, err := files.Open(path)
	if err != nil {
		t.Fatalf("Open %s: %v", path, err)
	}

	dir, ok := f.(fs.ReadDirFile)
	if !ok {
		t.Fatalf("Open %s: %T is not an fs.ReadDirFile", path, f)
	}

	return dir
}

// names lists entries as their names, a directory's with a slash.
func names(entries []fs.DirEntry) []string {
	var list []string

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() {
			name += "/"
		}

		list = append(list, name)
	}

	return list
}

// listed is a directory with two files, a full directory and an empty one.
func listed(t *testing.T) *sealeyetest.Files {
	t.Helper()

	files := sealeyetest.NewFiles(map[string]string{"/d/b.txt": "bee", "/d/a.txt": "", "/d/c/deep.txt": ""})
	if err := files.MkdirAll("/d/empty", 0o750); err != nil {
		t.Fatal(err)
	}

	return files
}

func TestFilesReadDirListsDirectChildrenByName(t *testing.T) {
	t.Parallel()

	got, err := openDir(t, listed(t), "/d").ReadDir(-1)
	if want := []string{"a.txt", "b.txt", "c/", "empty/"}; err != nil || !slices.Equal(names(got), want) {
		t.Errorf("got %v and %v, want %v", names(got), err, want)
	}
}

func TestFilesReadDirInSteps(t *testing.T) {
	t.Parallel()

	dir := openDir(t, listed(t), "/d")

	for _, want := range [][]string{{"a.txt", "b.txt", "c/"}, {"empty/"}} {
		got, err := dir.ReadDir(3)
		if err != nil || !slices.Equal(names(got), want) {
			t.Errorf("got %v and %v, want %v", names(got), err, want)
		}
	}

	if got, err := dir.ReadDir(3); len(got) != 0 || !errors.Is(err, io.EOF) {
		t.Errorf("got %v and %v at the end, want io.EOF", names(got), err)
	}

	if got, err := dir.ReadDir(0); len(got) != 0 || err != nil {
		t.Errorf("got %v and %v for the rest, want nothing", names(got), err)
	}
}

func TestFilesReadDirReturnsWhatIsLeft(t *testing.T) {
	t.Parallel()

	dir := openDir(t, listed(t), "/d")
	if _, err := dir.ReadDir(1); err != nil {
		t.Fatal(err)
	}

	got, err := dir.ReadDir(0)
	if want := []string{"b.txt", "c/", "empty/"}; err != nil || !slices.Equal(names(got), want) {
		t.Errorf("got %v and %v, want %v", names(got), err, want)
	}
}

func TestFilesReadDirOfAnEmptyDirectory(t *testing.T) {
	t.Parallel()

	files := listed(t)

	if got, err := openDir(t, files, "/d/empty").ReadDir(-1); len(got) != 0 || err != nil {
		t.Errorf("got %v and %v, want nothing", names(got), err)
	}

	if got, err := openDir(t, files, "/d/empty").ReadDir(1); len(got) != 0 || !errors.Is(err, io.EOF) {
		t.Errorf("got %v and %v, want io.EOF", names(got), err)
	}
}

func TestFilesReadDirRefusals(t *testing.T) {
	t.Parallel()

	files := listed(t)
	closed := openDir(t, files, "/d")

	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}

	var pathErr *fs.PathError

	if _, err := closed.ReadDir(-1); !errors.As(err, &pathErr) || !errors.Is(err, fs.ErrClosed) {
		t.Errorf("got %v after Close, want a *fs.PathError wrapping fs.ErrClosed", err)
	}

	if _, err := openDir(t, files, "/d/a.txt").ReadDir(-1); !errors.As(err, &pathErr) {
		t.Errorf("got %v for a file, want a *fs.PathError", err)
	}
}

func TestFilesReadDirEntriesAgreeWithStat(t *testing.T) {
	t.Parallel()

	files := listed(t)

	entries, err := openDir(t, files, "/d").ReadDir(-1)
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		want, statErr := files.Stat("/d/" + entry.Name())
		if statErr != nil {
			t.Fatal(statErr)
		}

		got, infoErr := entry.Info()
		if infoErr != nil || got.Name() != want.Name() || got.Size() != want.Size() || got.Mode() != want.Mode() {
			t.Errorf("got info %v and %v, want %v", got, infoErr, want)
		}

		if entry.IsDir() != want.IsDir() || entry.Type() != want.Mode().Type() {
			t.Errorf("%s: got type %v, want %v", entry.Name(), entry.Type(), want.Mode().Type())
		}
	}
}

func TestFilesReadDirShowsWhatWasThereAtOpen(t *testing.T) {
	t.Parallel()

	files := listed(t)
	dir := openDir(t, files, "/d")

	write(t, files, "/d/new.txt", "new")
	write(t, files, "/d/b.txt", "longer than before")

	if err := files.Remove("/d/a.txt"); err != nil {
		t.Fatal(err)
	}

	got, err := dir.ReadDir(-1)
	if want := []string{"a.txt", "b.txt", "c/", "empty/"}; err != nil || !slices.Equal(names(got), want) {
		t.Fatalf("got %v and %v, want %v", names(got), err, want)
	}

	if info, infoErr := got[1].Info(); infoErr != nil || info.Size() != int64(len("bee")) {
		t.Errorf("got info %v and %v, want the size at Open", info, infoErr)
	}
}

func TestFilesReadDirOfTheRootLeavesItOut(t *testing.T) {
	t.Parallel()

	got, err := openDir(t, listed(t), "/").ReadDir(-1)
	if want := []string{"d/"}; err != nil || !slices.Equal(names(got), want) {
		t.Errorf("got %v and %v, want %v", names(got), err, want)
	}
}

func TestFilesCreateWritesAndTruncates(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(map[string]string{"/etc/app.toml": "old contents"})

	write(t, files, "/etc/app.toml", "new")

	if got, ok := files.Read("/etc/app.toml"); !ok || got != "new" {
		t.Errorf("Read: got %q, %v, want new", got, ok)
	}

	info, err := files.Stat("/etc/app.toml")
	if err != nil || info.Mode().Perm() != 0o644 || info.Size() != 3 {
		t.Errorf("Stat: got %v, %v, want a 3 byte file that keeps its mode 0644", info, err)
	}
}

func TestFilesCreateNeedsTheDirectory(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(map[string]string{"/a/b.toml": "x"})

	if _, err := files.Create("/nope/c.toml", 0o644); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing parent: got %v, want fs.ErrNotExist", err)
	}

	if _, err := files.Create("/a", 0o644); err == nil {
		t.Error("Create over a directory: got nil, want an error")
	}

	if _, err := files.Create("/a/b.toml/c", 0o644); err == nil {
		t.Error("Create below a file: got nil, want an error")
	}
}

func TestFilesDirectoriesAreImpliedAndOpenable(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(map[string]string{"/a/b/c.toml": "x"})

	for _, dir := range []string{"/", "/a", "/a/b"} {
		info, err := files.Stat(dir)
		if err != nil || !info.IsDir() {
			t.Errorf("Stat %s: got %v, %v, want a directory", dir, info, err)
		}

		f, err := files.Open(dir)
		if err != nil {
			t.Errorf("Open %s: %v", dir, err)

			continue
		}

		if info, err = f.Stat(); err != nil || !info.IsDir() {
			t.Errorf("Open %s: got %v, %v, want a directory", dir, info, err)
		}

		_ = f.Close()
	}
}

func TestFilesMkdirAll(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(map[string]string{"/f": "x"})

	for range 2 {
		if err := files.MkdirAll("/x/y/z", 0o750); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
	}

	info, err := files.Stat("/x/y")
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0o750 {
		t.Errorf("Stat: got %v, %v, want a directory with mode 0750", info, err)
	}

	write(t, files, "/x/y/z/new.txt", "ok")

	if err = files.MkdirAll("/f/g", 0o750); err == nil {
		t.Error("MkdirAll below a file: got nil, want an error")
	}
}

func TestFilesRemove(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(map[string]string{"/a/b.toml": "x"})

	if err := files.Remove("/nothing"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: got %v, want fs.ErrNotExist", err)
	}

	if err := files.Remove("/a"); err == nil {
		t.Error("non-empty directory: got nil, want an error")
	}

	if err := files.Remove("/a/b.toml"); err != nil {
		t.Fatal(err)
	}

	if _, err := files.Stat("/a/b.toml"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("after Remove: got %v, want fs.ErrNotExist", err)
	}

	if err := files.Remove("/a"); err != nil {
		t.Errorf("empty directory: %v", err)
	}
}

func TestFilesPathsListsFilesOnly(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(map[string]string{"/b/2": "", "/a": ""})

	if err := files.MkdirAll("/empty", 0o755); err != nil {
		t.Fatal(err)
	}

	write(t, files, "/b/1", "x")

	if got, want := files.Paths(), []string{
		filepath.FromSlash("/a"),
		filepath.FromSlash("/b/1"),
		filepath.FromSlash("/b/2"),
	}; !slices.Equal(
		got,
		want,
	) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestFilesAreSafeForConcurrentUse(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(map[string]string{"/d/seed": "x"})

	var wg sync.WaitGroup

	for i := range 8 {
		wg.Go(func() {
			path := fmt.Sprintf("/d/%d", i)
			write(t, files, path, "x")

			if _, err := files.Stat(path); err != nil {
				t.Error(err)
			}

			files.Paths()
		})
	}

	wg.Wait()

	if got := len(files.Paths()); got != 9 {
		t.Errorf("got %d files, want 9", got)
	}
}

func TestFilesCreateGivesANewFileItsMode(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(map[string]string{"/a/b": "x"})

	write(t, files, "/a/new", "x")

	info, err := files.Stat("/a/new")
	if err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("Stat: got %v, %v, want mode 0640", info, err)
	}
}

func TestFilesBelowAFileIsNotMissing(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(map[string]string{"/f": "x"})

	for name, err := range map[string]error{
		"Open":   second(files.Open("/f/child")),
		"Stat":   second(files.Stat("/f/child")),
		"Create": second(files.Create("/f/child/grandchild", 0o644)),
		"Remove": files.Remove("/f/child"),
	} {
		if err == nil || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: got %v, want an error that is not fs.ErrNotExist", name, err)
		}
	}
}

func second[T any](_ T, err error) error { return err }

func TestFilesTrailingSeparatorNeedsADirectory(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(map[string]string{"/f": "x", "/d/g": "y"})
	sep := string(filepath.Separator)

	if err := files.Remove(filepath.FromSlash("/f") + sep); err == nil {
		t.Error("Remove of a file with a trailing separator: got nil, want an error")
	}

	if _, ok := files.Read("/f"); !ok {
		t.Error("the file was removed")
	}

	if _, err := files.Stat(filepath.FromSlash("/d") + sep); err != nil {
		t.Errorf("Stat of a directory with a trailing separator: %v", err)
	}
}

func TestFilesReadingADirectoryFails(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(map[string]string{"/a/b": "x"})

	f, err := files.Open("/a")
	if err != nil {
		t.Fatal(err)
	}

	if _, err = io.ReadAll(f); err == nil {
		t.Error("got nil, want an error")
	}
}

func TestFilesRemoveRefusals(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(map[string]string{"/a/b": "x"})

	if err := files.Remove("/a"); !errors.Is(err, fs.ErrExist) {
		t.Errorf("non-empty directory: got %v, want fs.ErrExist", err)
	}

	if err := sealeyetest.NewFiles(nil).Remove(string(filepath.Separator)); err == nil {
		t.Error("root: got nil, want an error")
	}

	if _, err := files.Stat("/a/b"); err != nil {
		t.Errorf("the files are gone: %v", err)
	}
}

func TestFilesWritersHaveTheirOwnOffset(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(nil)

	first, err := files.Create("/f", 0o644)
	if err != nil {
		t.Fatal(err)
	}

	second, err := files.Create("/f", 0o644)
	if err != nil {
		t.Fatal(err)
	}

	_, _ = io.WriteString(first, "ab")
	_, _ = io.WriteString(second, "Z")

	if got, _ := files.Read("/f"); got != "Zb" {
		t.Errorf("got %q, want Zb", got)
	}
}

func TestFilesClosedHandlesFail(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(map[string]string{"/r": "x"})

	r, err := files.Open("/r")
	if err != nil {
		t.Fatal(err)
	}

	w, err := files.Create("/w", 0o644)
	if err != nil {
		t.Fatal(err)
	}

	_ = r.Close()
	_ = w.Close()

	if _, err = io.ReadAll(r); !errors.Is(err, fs.ErrClosed) {
		t.Errorf("read after Close: got %v, want fs.ErrClosed", err)
	}

	if _, err = r.Stat(); !errors.Is(err, fs.ErrClosed) {
		t.Errorf("Stat after Close: got %v, want fs.ErrClosed", err)
	}

	if _, err = io.WriteString(w, "x"); !errors.Is(err, fs.ErrClosed) {
		t.Errorf("write after Close: got %v, want fs.ErrClosed", err)
	}
}

func TestFilesCreateWithTrailingSeparatorFails(t *testing.T) {
	t.Parallel()

	files := sealeyetest.NewFiles(map[string]string{"/f": "keep"})

	if _, err := files.Create(filepath.FromSlash("/f")+string(filepath.Separator), 0o644); err == nil {
		t.Error("got nil, want an error")
	}

	if got, _ := files.Read("/f"); got != "keep" {
		t.Errorf("the file now holds %q", got)
	}
}
