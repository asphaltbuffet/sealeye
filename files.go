package sealeye

import (
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
)

// Files is how a command reads and writes files. A program supplies one that
// uses the disk and a test supplies one in memory, so that a command behaves
// the same in both. Every path is absolute: [IO] makes a relative path absolute
// before it calls Files.
//
// Errors are [*fs.PathError] values, so that [errors.Is] with [fs.ErrNotExist] and
// the like work with every implementation.
type Files interface {
	// Open opens a file or a directory for reading. An opened directory
	// implements [fs.ReadDirFile]. The order of its entries isn't promised, so a
	// command that cares sorts them.
	Open(path string) (fs.File, error)

	// Create creates a file, or truncates it, for writing. The directory must
	// exist. A new file gets perm, before the process's umask.
	Create(path string, perm fs.FileMode) (io.WriteCloser, error)

	// Stat describes a file or a directory.
	Stat(path string) (fs.FileInfo, error)

	// Remove removes a file or an empty directory.
	Remove(path string) error

	// MkdirAll creates a directory and any missing parents. A new directory
	// gets perm, before the process's umask.
	MkdirAll(path string, perm fs.FileMode) error
}

// noFiles is what a program that supplies no [Files] gets: nothing to read, and
// nowhere to write.
type noFiles struct{}

func (noFiles) Open(path string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
}

func (noFiles) Create(path string, _ fs.FileMode) (io.WriteCloser, error) {
	return nil, &fs.PathError{Op: "create", Path: path, Err: fs.ErrPermission}
}

func (noFiles) Stat(path string) (fs.FileInfo, error) {
	return nil, &fs.PathError{Op: "stat", Path: path, Err: fs.ErrNotExist}
}

func (noFiles) Remove(path string) error {
	return &fs.PathError{Op: "remove", Path: path, Err: fs.ErrNotExist}
}

func (noFiles) MkdirAll(path string, _ fs.FileMode) error {
	return &fs.PathError{Op: "mkdir", Path: path, Err: fs.ErrPermission}
}

// errNoDir is why a relative path fails when the program supplied no working
// directory.
var errNoDir = errors.New("relative path, and the working directory is unknown or not absolute")

// relativeFiles makes relative paths absolute, then passes them on.
type relativeFiles struct {
	files Files
	dir   string
}

func (r relativeFiles) abs(op, path string) (string, error) {
	if path == "" {
		return "", &fs.PathError{Op: op, Path: path, Err: fs.ErrNotExist}
	}

	if filepath.IsAbs(path) {
		return path, nil
	}

	if !rooted(r.dir) {
		return "", &fs.PathError{Op: op, Path: path, Err: errNoDir}
	}

	joined := filepath.Join(r.dir, path)

	// Join drops a trailing separator, which says that the path is a directory.
	if hasSeparatorSuffix(path) && !hasSeparatorSuffix(joined) {
		joined += string(filepath.Separator)
	}

	return joined, nil
}

func (r relativeFiles) Open(path string) (fs.File, error) {
	abs, err := r.abs("open", path)
	if err != nil {
		return nil, err
	}

	return r.files.Open(abs)
}

func (r relativeFiles) Create(path string, perm fs.FileMode) (io.WriteCloser, error) {
	abs, err := r.abs("create", path)
	if err != nil {
		return nil, err
	}

	return r.files.Create(abs, perm)
}

func (r relativeFiles) Stat(path string) (fs.FileInfo, error) {
	abs, err := r.abs("stat", path)
	if err != nil {
		return nil, err
	}

	return r.files.Stat(abs)
}

func (r relativeFiles) Remove(path string) error {
	abs, err := r.abs("remove", path)
	if err != nil {
		return err
	}

	return r.files.Remove(abs)
}

func (r relativeFiles) MkdirAll(path string, perm fs.FileMode) error {
	abs, err := r.abs("mkdir", path)
	if err != nil {
		return err
	}

	return r.files.MkdirAll(abs, perm)
}

// rooted reports whether a path starts at the root of a drive or of the whole
// disk. On Windows "/work" has no drive, yet it can be a working directory.
func rooted(path string) bool {
	return filepath.IsAbs(path) || strings.HasPrefix(path, "/") || strings.HasPrefix(path, string(filepath.Separator))
}

func hasSeparatorSuffix(path string) bool {
	return strings.HasSuffix(path, "/") || strings.HasSuffix(path, string(filepath.Separator))
}
