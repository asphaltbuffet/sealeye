package sealeyetest

import (
	"bytes"
	"io"
	"io/fs"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Files is a [sealeye.Files] in memory. It fails where the disk does: a file
// can't be created in a directory that doesn't exist, and a directory that has
// something in it can't be removed. Its directories are implied by the paths of
// the files below them. It is safe for concurrent use. A file opened for
// reading shows what it held at the time of Open.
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

	opOpen   = "open"
	opStat   = "stat"
	opRemove = "remove"
	opMkdir  = "mkdir"

	opReadDir = "readdir"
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

// find cleans a path and looks for what is at it, with the lock held. A file
// where a directory should be is an error that isn't "not found", as on a
// disk, and so is a trailing separator after a file.
func (f *Files) find(op, raw string) (string, *node, error) {
	path := filepath.Clean(raw)

	if err := f.checkAncestors(op, path); err != nil {
		return path, nil, err
	}

	n, ok := f.nodes[path]
	if !ok {
		return path, nil, &fs.PathError{Op: op, Path: path, Err: fs.ErrNotExist}
	}

	if !n.dir && hasSeparatorSuffix(raw) {
		return path, nil, &fs.PathError{Op: op, Path: path, Err: errNotDir}
	}

	return path, n, nil
}

// checkAncestors fails if a file is in the way above path.
func (f *Files) checkAncestors(op, path string) error {
	for dir := filepath.Dir(path); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if n, ok := f.nodes[dir]; ok && !n.dir {
			return &fs.PathError{Op: op, Path: path, Err: errNotDir}
		}
	}

	return nil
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
func (f *Files) Open(raw string) (fs.File, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	path, n, err := f.find(opOpen, raw)
	if err != nil {
		return nil, err
	}

	opened := &openFile{reader: bytes.NewReader(slices.Clone(n.data)), info: n.info(path)}
	if n.dir {
		opened.entries = f.entries(path)
	}

	return opened, nil
}

// entries describes what is directly in a directory, by name, with the lock held.
func (f *Files) entries(dir string) []fs.DirEntry {
	var entries []fs.DirEntry

	for path, n := range f.nodes {
		// The root is its own parent.
		if path != dir && filepath.Dir(path) == dir {
			entries = append(entries, fs.FileInfoToDirEntry(n.info(path)))
		}
	}

	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })

	return entries
}

// Create implements [sealeye.Files].
func (f *Files) Create(raw string, perm fs.FileMode) (io.WriteCloser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	path := filepath.Clean(raw)

	// A trailing separator names a directory, which can't be created as a file.
	if hasSeparatorSuffix(raw) {
		return nil, &fs.PathError{Op: opOpen, Path: path, Err: errIsDir}
	}

	if err := f.checkAncestors(opOpen, path); err != nil {
		return nil, err
	}

	if _, ok := f.nodes[filepath.Dir(path)]; !ok {
		return nil, &fs.PathError{Op: opOpen, Path: path, Err: fs.ErrNotExist}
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

	return &writer{files: f, node: n, path: path}, nil
}

// Stat implements [sealeye.Files].
func (f *Files) Stat(raw string) (fs.FileInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	path, n, err := f.find(opStat, raw)
	if err != nil {
		return nil, err
	}

	return n.info(path), nil
}

// Remove implements [sealeye.Files].
func (f *Files) Remove(raw string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	path, n, err := f.find(opRemove, raw)
	if err != nil {
		return err
	}

	if path == filepath.Dir(path) {
		return &fs.PathError{Op: opRemove, Path: path, Err: errBusy}
	}

	if n.dir {
		prefix := strings.TrimSuffix(path, string(filepath.Separator)) + string(filepath.Separator)

		for other := range f.nodes {
			if strings.HasPrefix(other, prefix) {
				return &fs.PathError{Op: opRemove, Path: path, Err: errNotEmpty}
			}
		}
	}

	delete(f.nodes, path)

	return nil
}

// MkdirAll implements [sealeye.Files].
func (f *Files) MkdirAll(raw string, perm fs.FileMode) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	path := filepath.Clean(raw)

	// A file may be in the way, anywhere along the path.
	for p := path; ; p = filepath.Dir(p) {
		if n, ok := f.nodes[p]; ok && !n.dir {
			return &fs.PathError{Op: opMkdir, Path: p, Err: errNotDir}
		}

		if p == filepath.Dir(p) {
			break
		}
	}

	f.mkdirs(path, perm.Perm())

	return nil
}

// fsError is an error that the disk gives, with the class that [errors.Is]
// reports for it, if the standard library has one.
type fsError struct {
	text string
	is   error
}

func (e *fsError) Error() string        { return e.text }
func (e *fsError) Is(target error) bool { return e.is != nil && target == e.is }

var (
	errNotDir   = &fsError{text: "not a directory"}
	errIsDir    = &fsError{text: "is a directory"}
	errNotEmpty = &fsError{text: "directory not empty", is: fs.ErrExist}
	errBusy     = &fsError{text: "device or resource busy"}
	errTooBig   = &fsError{text: "file too large"}
)

func (n *node) info(path string) fs.FileInfo {
	return info{name: filepath.Base(path), size: int64(len(n.data)), mode: n.mode, dir: n.dir}
}

// writer writes to a file that Create has made, so the file is there before
// anything is written, as it is on a disk. Each writer has its own offset.
type writer struct {
	files  *Files
	node   *node
	path   string
	offset int
	closed bool
}

func (w *writer) Write(p []byte) (int, error) {
	w.files.mu.Lock()
	defer w.files.mu.Unlock()

	if w.closed {
		return 0, &fs.PathError{Op: "write", Path: w.path, Err: fs.ErrClosed}
	}

	if len(p) > math.MaxInt32-w.offset {
		return 0, &fs.PathError{Op: "write", Path: w.path, Err: errTooBig}
	}

	end := w.offset + len(p)
	if end > len(w.node.data) {
		w.node.data = append(w.node.data, make([]byte, end-len(w.node.data))...)
	}

	copy(w.node.data[w.offset:], p)
	w.offset = end

	return len(p), nil
}

func (w *writer) Close() error {
	w.files.mu.Lock()
	defer w.files.mu.Unlock()

	if w.closed {
		return &fs.PathError{Op: "close", Path: w.path, Err: fs.ErrClosed}
	}

	w.closed = true

	return nil
}

type openFile struct {
	reader *bytes.Reader
	info   fs.FileInfo
	closed atomic.Bool

	// entries is what ReadDir has yet to return, of a directory.
	entries []fs.DirEntry
}

// ReadDir implements [fs.ReadDirFile].
func (o *openFile) ReadDir(n int) ([]fs.DirEntry, error) {
	switch {
	case o.closed.Load():
		return nil, &fs.PathError{Op: opReadDir, Path: o.info.Name(), Err: fs.ErrClosed}
	case !o.info.IsDir():
		return nil, &fs.PathError{Op: opReadDir, Path: o.info.Name(), Err: errNotDir}
	}

	count := len(o.entries)
	if n > 0 {
		if count == 0 {
			return nil, io.EOF
		}

		count = min(n, count)
	}

	read := o.entries[:count:count]
	o.entries = o.entries[count:]

	return read, nil
}

func (o *openFile) Read(p []byte) (int, error) {
	switch {
	case o.closed.Load():
		return 0, &fs.PathError{Op: "read", Path: o.info.Name(), Err: fs.ErrClosed}
	case o.info.IsDir():
		return 0, &fs.PathError{Op: "read", Path: o.info.Name(), Err: errIsDir}
	}

	return o.reader.Read(p)
}

func (o *openFile) Stat() (fs.FileInfo, error) {
	if o.closed.Load() {
		return nil, &fs.PathError{Op: opStat, Path: o.info.Name(), Err: fs.ErrClosed}
	}

	return o.info, nil
}

func (o *openFile) Close() error {
	if o.closed.Swap(true) {
		return &fs.PathError{Op: "close", Path: o.info.Name(), Err: fs.ErrClosed}
	}

	return nil
}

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

func hasSeparatorSuffix(path string) bool {
	return strings.HasSuffix(path, "/") || strings.HasSuffix(path, string(filepath.Separator))
}
