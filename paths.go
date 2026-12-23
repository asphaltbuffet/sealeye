package sealeye

import (
	"errors"
	"io"
	"io/fs"
	"reflect"
)

// stdStream is the name that a [File] gives to standard input or output.
const stdStream = "-"

// Path is a value that names a location, such as a directory to work in. It is
// kept as the user typed it, and a relative path is relative to the directory
// the program was started in.
//
// A Path is not checked unless a rule says so: use [Exists], [Dir], [NotDir] or
// [Readable]. The rules read through [IO.Files], so they work in a test.
type Path string

// File is a value that names a file to read or write. The name "-" means standard
// input when the file is read, and standard output when it is written.
//
// A File is opened lazily. Reading the input never touches the file, so a flag
// that is not used, or that a command does not get to, leaves the file alone.
// The handler opens it with [File.Open] or [File.Create] and closes it.
type File string

// Open opens the file for reading. The name "-" gives standard input, and
// closing that leaves it open. Open is lazy: this is the first time the file
// is touched. A failure is a [*fs.PathError].
func (f File) Open(streams *IO) (io.ReadCloser, error) {
	if f == stdStream {
		return io.NopCloser(streams.In), nil
	}

	file, err := streams.Files.Open(string(f))
	if err != nil {
		return nil, err
	}

	return file, nil
}

// Create creates the file, or truncates it, and opens it for writing. The name
// "-" gives standard output, and closing that leaves it open. Create is lazy:
// this is the first time the file is touched. The directory must exist. A
// failure is a [*fs.PathError].
func (f File) Create(streams *IO) (io.WriteCloser, error) {
	if f == stdStream {
		return nopWriteCloser{streams.Out}, nil
	}

	return streams.Files.Create(string(f), 0o666) //nolint:mnd // the usual mode for a new file, before the umask
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

// namesFile reports whether a value of type t is a [Path] or a [File], through
// pointers and lists.
func namesFile(t reflect.Type) bool {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice {
		t = t.Elem()
	}

	return t == reflect.TypeFor[Path]() || t == reflect.TypeFor[File]()
}

// Exists accepts a path that names a file or a directory.
func Exists() Rule[Path] {
	return pathRule(func(files Files, p Path) error {
		_, err := files.Stat(string(p))

		return statProblem(err)
	})
}

// Dir accepts a path that names a directory.
func Dir() Rule[Path] {
	return pathRule(func(files Files, p Path) error {
		info, err := files.Stat(string(p))
		if err != nil {
			return statProblem(err)
		}

		if !info.IsDir() {
			return errors.New("is not a directory")
		}

		return nil
	})
}

// NotDir accepts a path that names something other than a directory. It must
// exist.
func NotDir() Rule[Path] {
	return pathRule(func(files Files, p Path) error {
		info, err := files.Stat(string(p))
		if err != nil {
			return statProblem(err)
		}

		if info.IsDir() {
			return errors.New("is a directory")
		}

		return nil
	})
}

// Readable accepts a path that can be opened for reading.
func Readable() Rule[Path] {
	return pathRule(func(files Files, p Path) error {
		f, err := files.Open(string(p))
		if err != nil {
			return statProblem(err)
		}

		return f.Close()
	})
}

// pathRule makes a rule that needs the files. It accepts everything when it
// has none, as when the definition is checked.
func pathRule(fn func(Files, Path) error) Rule[Path] {
	with := func(p Path, files Files) error {
		if files == nil {
			return nil
		}

		return fn(files, p)
	}

	return Rule[Path]{check: func(p Path) error { return with(p, nil) }, checkWith: with}
}

func statProblem(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return errors.New("does not exist")
	case errors.Is(err, fs.ErrPermission):
		return errors.New("is not permitted")
	default:
		return errors.New("cannot be read")
	}
}
