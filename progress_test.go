package sealeye_test

import (
	"context"
	"errors"
	"io"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/asphaltbuffet/sealeye"
	"github.com/asphaltbuffet/sealeye/sealeyetest"
)

func TestDoAsPlainLines(t *testing.T) {
	t.Parallel()

	boom := errors.New("boom")

	for name, tt := range map[string]struct {
		work   func(context.Context, *sealeye.Task) error
		err    error
		stderr string
	}{
		"succeeds": {
			func(context.Context, *sealeye.Task) error { return nil },
			nil, "Downloading\nDownloading: done\n",
		},
		"fails": {
			func(context.Context, *sealeye.Task) error { return boom },
			boom, "Downloading\nDownloading: failed\n",
		},
		"describes its result": {
			func(_ context.Context, task *sealeye.Task) error { task.Done("3 files"); return nil },
			nil, "Downloading\nDownloading: done (3 files)\n",
		},
		"first end wins": {
			func(_ context.Context, task *sealeye.Task) error {
				task.Fail("too slow")
				task.Done("3 files")

				return nil
			},
			nil, "Downloading\nDownloading: failed (too slow)\n",
		},
		"details are not repeated": {
			func(_ context.Context, task *sealeye.Task) error {
				task.Total(10)
				task.Add(5)
				task.Detail("page 1")
				task.Start()

				return nil
			},
			nil, "Downloading\nDownloading: done\n",
		},
		"text with line breaks": {
			func(_ context.Context, task *sealeye.Task) error { task.Done("a\r\nb\tc\x1b[2J"); return nil },
			nil, "Downloading\nDownloading: done (a  b c [2J)\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			streams, out := sealeyetest.IO(t)

			if err := streams.Do(t.Context(), "Downloading", tt.work); !errors.Is(err, tt.err) {
				t.Errorf("got %v", err)
			}

			if got := out.Stderr.String(); got != tt.stderr || out.Stdout.Len() > 0 {
				t.Errorf("got %q and %q on stdout", got, out.Stdout.String())
			}
		})
	}
}

func TestTasksAsPlainLines(t *testing.T) {
	t.Parallel()

	boom := errors.New("boom")
	streams, out := sealeyetest.IO(t)

	var late *sealeye.Task

	err := streams.Tasks(t.Context(), func(_ context.Context, list *sealeye.TaskList) error {
		one, two := list.Add("one"), list.Add("two")
		list.Add("never started")

		late = list.Add("late")
		one.Start()
		two.Done("") // also starts it
		one.Fail("")

		return boom
	})
	if !errors.Is(err, boom) {
		t.Errorf("got %v", err)
	}

	late.Done("") // after the list has ended

	if got := out.Stderr.String(); got != "one\ntwo\ntwo: done\none: failed\n" {
		t.Errorf("got %q", got)
	}
}

func TestProgressIsHidden(t *testing.T) {
	t.Parallel()

	app := handlerApp(func(ctx context.Context, io *sealeye.IO) (string, error) {
		return "result", io.Do(ctx, "Downloading", func(context.Context, *sealeye.Task) error { return nil })
	})

	for line, stdout := range map[string]string{
		"do -q": "result\n", "do -qq": "", "do --json": "\"result\"\n",
	} {
		invoke(t, app, args(line)).want(t, 0, stdout, "")
	}
}

func TestWorkRunsInTheCallersGoroutine(t *testing.T) {
	t.Parallel()

	streams, _ := sealeyetest.IO(t)
	done := make(chan bool, 1)

	go func() {
		returned := false

		defer func() { done <- returned }()

		_ = streams.Do(t.Context(), "exit", func(context.Context, *sealeye.Task) error {
			runtime.Goexit()

			return nil
		})
		returned = true
	}()

	if <-done {
		t.Error("Goexit ended another goroutine")
	}
}

func TestTaskIsAWriter(t *testing.T) {
	t.Parallel()

	streams, _ := sealeyetest.IO(t)

	var dst strings.Builder

	err := streams.Do(t.Context(), "copy", func(_ context.Context, task *sealeye.Task) error {
		_, err := io.Copy(&dst, io.TeeReader(strings.NewReader("content"), task))

		return err
	})
	if err != nil || dst.String() != "content" {
		t.Errorf("got %q, %v", dst.String(), err)
	}
}

func TestParallelProgressAndWarnings(t *testing.T) {
	t.Parallel()

	const workers = 10

	app := handlerApp(func(ctx context.Context, io *sealeye.IO) (string, error) {
		return "", io.Tasks(ctx, func(_ context.Context, list *sealeye.TaskList) error {
			var group sync.WaitGroup
			for range workers {
				group.Go(func() {
					task := list.Add("row")
					task.Start()
					task.Add(1)
					io.Warn("careful")
					io.Status("working")
					task.Done("")
				})
			}

			group.Wait()

			return nil
		})
	})

	lines := strings.Split(strings.TrimSuffix(sealeyetest.Run(t, app, "do").Stderr, "\n"), "\n")
	slices.Sort(lines)

	want := slices.Concat(
		slices.Repeat([]string{"row"}, workers), slices.Repeat([]string{"row: done"}, workers),
		slices.Repeat([]string{"warning: careful"}, workers), slices.Repeat([]string{"working"}, workers),
	)
	if !slices.Equal(lines, want) {
		t.Errorf("got %q", lines)
	}
}
