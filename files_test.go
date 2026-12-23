package sealeye_test

import (
	"errors"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

func TestFilesWithoutHostFilesIsEmptyAndReadOnly(t *testing.T) {
	t.Parallel()

	files := sealeye.NewIO(sealeye.Invocation{Dir: "/work"}).Files

	if _, err := files.Open("/work/a.txt"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Open: got %v, want fs.ErrNotExist", err)
	}

	if _, err := files.Stat("/work/a.txt"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat: got %v, want fs.ErrNotExist", err)
	}

	if err := files.Remove("/work/a.txt"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Remove: got %v, want fs.ErrNotExist", err)
	}

	if _, err := files.Create("/work/a.txt", 0o644); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("Create: got %v, want fs.ErrPermission", err)
	}

	if err := files.MkdirAll("/work/d", 0o755); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("MkdirAll: got %v, want fs.ErrPermission", err)
	}
}

func TestFilesRelativePathWithoutDirFails(t *testing.T) {
	t.Parallel()

	files := sealeye.NewIO(sealeye.Invocation{}).Files

	_, err := files.Open("a.txt")
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want an error that says there is no working directory", err)
	}

	var pathErr *fs.PathError
	if !errors.As(err, &pathErr) || pathErr.Path != "a.txt" {
		t.Errorf("got %#v, want a *fs.PathError for a.txt", err)
	}
}

// spy records the paths that reach a Files.
type spy struct {
	sealeye.Files

	paths []string
}

func (s *spy) Stat(path string) (fs.FileInfo, error) {
	s.paths = append(s.paths, path)

	return nil, fs.ErrNotExist
}

func TestFilesEmptyPathDoesNotMeanTheWorkingDirectory(t *testing.T) {
	t.Parallel()

	files := &spy{}
	io := sealeye.NewIO(sealeye.Invocation{Files: files, Dir: "/work"})

	if _, err := io.Files.Stat(""); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("got %v, want fs.ErrNotExist", err)
	}

	if len(files.paths) != 0 {
		t.Errorf("the empty path reached Files as %q", files.paths)
	}
}

func TestFilesRelativeDirIsRejected(t *testing.T) {
	t.Parallel()

	files := &spy{}
	io := sealeye.NewIO(sealeye.Invocation{Files: files, Dir: "work"})

	if _, err := io.Files.Stat("a.txt"); err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("got %v, want an error about the working directory", err)
	}

	if len(files.paths) != 0 {
		t.Errorf("a relative path reached Files as %q", files.paths)
	}
}

func TestFilesRelativePathKeepsItsTrailingSeparator(t *testing.T) {
	t.Parallel()

	files := &spy{}
	io := sealeye.NewIO(sealeye.Invocation{Files: files, Dir: "/work"})

	_, _ = io.Files.Stat("d" + string(filepath.Separator))

	want := filepath.FromSlash("/work/d") + string(filepath.Separator)
	if len(files.paths) != 1 || files.paths[0] != want {
		t.Errorf("Files got %q, want [%q]", files.paths, want)
	}
}
