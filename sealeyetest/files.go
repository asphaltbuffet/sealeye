package sealeyetest

import (
	"bytes"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Files is a [sealeye.Files] in memory. It fails where the disk does: a file
// can't be created in a directory that doesn't exist, and a directory that has
// something in it can't be removed. Its directories are implied by the paths of
// the files below them. It is safe for concurrent use.
type Files struct {
	mu    sync.Mutex
	nodes map[string]*node
}

type node struct {
	dir  bool
	mode fs.FileMode
	data []byte
}

const (
	fileMode = 0o644
	dirMode  = 0o755
)

// NewFiles returns files with the given contents, by absolute path. The
// directories above them exist.
func NewFiles(contents map[string]string) *Files {
	f := &Files{nodes: map[string]*node{string(filepath.Separator): {dir: true, mode: dirMode}}}

	for path, text := range contents {
		path = filepath.Clean(path)
		f.mkdirs(filepath.Dir(path), dirMode)
		f.nodes[path] = &node{mode: fileMode, data: []byte(text)}
	}

	return f
}

// mkdirs creates a directory and its parents, and the caller holds the lock or
// owns f.
func (f *Files) mkdirs(path string, perm fs.FileMode) {
	for ; ; path = filepath.Dir(path) {
		if _, ok := f.nodes[path]; ok {
			return
		}

		f.nodes[path] = &node{dir: true, mode: perm}
	}
}

// Read returns the text of a file, and whether there is one.
func (f *Files) Read(path string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	n, ok := f.nodes[filepath.Clean(path)]
	if !ok || n.dir {
		return "", false
	}

	return string(n.data), true
}

// Paths returns the path of every file, in order. Directories are left out.
func (f *Files) Paths() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	var paths []string

	for path, n := range f.nodes {
		if !n.dir {
			paths = append(paths, path)
		}
	}

	slices.Sort(paths)

	return paths
}

// Open implements [sealeye.Files].
func (f *Files) Open(path string) (fs.File, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	path = filepath.Clean(path)

	n, ok := f.nodes[path]
	if !ok {
		return nil, &fs.PathError{Op: opOpen, Path: path, Err: fs.ErrNotExist}
	}

	return &openFile{Reader: bytes.NewReader(slices.Clone(n.data)), info: n.info(path)}, nil
}

// Create implements [sealeye.Files].
func (f *Files) Create(path string, perm fs.FileMode) (io.WriteCloser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	path = filepath.Clean(path)

	parent, ok := f.nodes[filepath.Dir(path)]

	switch {
	case !ok:
		return nil, &fs.PathError{Op: opOpen, Path: path, Err: fs.ErrNotExist}
	case !parent.dir:
		return nil, &fs.PathError{Op: opOpen, Path: path, Err: errNotDir}
	}

	n, ok := f.nodes[path]

	switch {
	case ok && n.dir:
		return nil, &fs.PathError{Op: opOpen, Path: path, Err: errIsDir}
	case ok:
		n.data = nil
	default:
		n = &node{mode: perm.Perm()}
		f.nodes[path] = n
	}

	return &writer{files: f, node: n}, nil
}

// Stat implements [sealeye.Files].
func (f *Files) Stat(path string) (fs.FileInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	path = filepath.Clean(path)

	n, ok := f.nodes[path]
	if !ok {
		return nil, &fs.PathError{Op: "stat", Path: path, Err: fs.ErrNotExist}
	}

	return n.info(path), nil
}

// Remove implements [sealeye.Files].
func (f *Files) Remove(path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	path = filepath.Clean(path)

	n, ok := f.nodes[path]
	if !ok {
		return &fs.PathError{Op: "remove", Path: path, Err: fs.ErrNotExist}
	}

	if n.dir {
		prefix := strings.TrimSuffix(path, string(filepath.Separator)) + string(filepath.Separator)

		for other := range f.nodes {
			if other != path && strings.HasPrefix(other, prefix) {
				return &fs.PathError{Op: "remove", Path: path, Err: errNotEmpty}
			}
		}
	}

	delete(f.nodes, path)

	return nil
}

// MkdirAll implements [sealeye.Files].
func (f *Files) MkdirAll(path string, perm fs.FileMode) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	path = filepath.Clean(path)

	// A file may be in the way, anywhere along the path.
	for p := path; ; p = filepath.Dir(p) {
		if n, ok := f.nodes[p]; ok && !n.dir {
			return &fs.PathError{Op: "mkdir", Path: p, Err: errNotDir}
		}

		if p == filepath.Dir(p) {
			break
		}
	}

	f.mkdirs(path, perm.Perm())

	return nil
}

const opOpen = "open"

type fsError string

func (e fsError) Error() string { return string(e) }

const (
	errNotDir   fsError = "not a directory"
	errIsDir    fsError = "is a directory"
	errNotEmpty fsError = "directory not empty"
)

func (n *node) info(path string) fs.FileInfo {
	return info{name: filepath.Base(path), size: int64(len(n.data)), mode: n.mode, dir: n.dir}
}

// writer writes to a file that Create has made, so the file is there before
// anything is written, as it is on a disk.
type writer struct {
	files *Files
	node  *node
}

func (w *writer) Write(p []byte) (int, error) {
	w.files.mu.Lock()
	defer w.files.mu.Unlock()

	w.node.data = append(w.node.data, p...)

	return len(p), nil
}

func (w *writer) Close() error { return nil }

type openFile struct {
	*bytes.Reader

	info fs.FileInfo
}

func (o *openFile) Stat() (fs.FileInfo, error) { return o.info, nil }
func (o *openFile) Close() error               { return nil }

type info struct {
	name string
	size int64
	mode fs.FileMode
	dir  bool
}

func (i info) Name() string       { return i.name }
func (i info) Size() int64        { return i.size }
func (i info) ModTime() time.Time { return time.Time{} }
func (i info) IsDir() bool        { return i.dir }
func (i info) Sys() any           { return nil }

func (i info) Mode() fs.FileMode {
	if i.dir {
		return i.mode | fs.ModeDir
	}

	return i.mode
}
