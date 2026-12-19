package sealeye_test

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/asphaltbuffet/sealeye"
)

const tick = 100 * time.Millisecond

func TestDisplayIsDrawnAndCleared(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		_, out := liveRun(t, rowUI{}, func(ctx context.Context, io *sealeye.IO, out *recorder) error {
			return io.Do(ctx, "Load", func(_ context.Context, task *sealeye.Task) error {
				time.Sleep(tick / 2)

				if out.String() != "" {
					t.Errorf("drawn at once: %q", out.String())
				}

				task.Total(4)
				task.Add(1)
				time.Sleep(tick)
				wantScreen(t, out, testHeight, "Load running 1/4")
				time.Sleep(tick)

				if out.count() != 2 {
					t.Errorf("drawn %d times, want 2", out.count())
				}

				return nil
			})
		})
		wantScreen(t, out, testHeight)
	})
}

func TestCursorIsHiddenWhileDrawing(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		want := func(out *recorder, when string, hidden bool) {
			if cursorHidden(out.String()) != hidden {
				t.Errorf("%s: hidden is %v", when, !hidden)
			}
		}

		answer := make(chan struct{})

		_, out := liveRunWith(t, rowUI{}, func(ctx context.Context, io *sealeye.IO, out *recorder) error {
			return io.Do(ctx, "Load", func(ctx context.Context, _ *sealeye.Task) error {
				want(out, "before the first picture", false)
				time.Sleep(tick + tick/2)
				want(out, "with a picture", true)
				io.Status("a line")
				want(out, "after a line above the picture", true)

				go func() {
					time.Sleep(2 * tick)
					want(out, "during a prompt", false)
					close(answer)
				}()

				_, err := io.Ask(ctx, "Name", "", "")

				time.Sleep(2 * tick)
				want(out, "after the prompt", true)

				return err
			})
		}, func(inv *sealeye.Invocation) { inv.Stdin = slowReader{answer} })
		want(out, "at the end", false)

		if n := strings.Count(out.String(), "\x1b[?25l"); n != 2 {
			t.Errorf("hidden %d times, want 2", n)
		}
	})
}

// slowReader gives one line once ready is closed.
type slowReader struct{ ready chan struct{} }

func (r slowReader) Read(p []byte) (int, error) {
	<-r.ready

	return copy(p, "Ada\n"), nil
}

func TestQuickWorkDrawsNothing(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		_, out := liveRun(t, rowUI{}, func(ctx context.Context, io *sealeye.IO, _ *recorder) error {
			return io.Do(ctx, "Load", func(context.Context, *sealeye.Task) error { return nil })
		})

		if out.String() != "" {
			t.Errorf("got %q", out.String())
		}
	})
}

func TestDisplayIsShared(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		wait := func(context.Context, *sealeye.Task) error { time.Sleep(4 * tick); return nil }

		_, out := liveRun(t, rowUI{}, func(ctx context.Context, io *sealeye.IO, out *recorder) error {
			return io.Do(ctx, "outer", func(ctx context.Context, _ *sealeye.Task) error {
				var group sync.WaitGroup

				group.Go(func() { _ = io.Do(ctx, "left", wait) })
				synctest.Wait()
				group.Go(func() { _ = io.Do(ctx, "right", wait) })
				time.Sleep(tick + tick/2)
				wantScreen(t, out, testHeight, "outer running 0/0", "left running 0/0", "right running 0/0")
				group.Wait()
				wantScreen(t, out, testHeight, "outer running 0/0") // at once, not at the next tick

				return nil
			})
		})
		wantScreen(t, out, testHeight)
	})
}

func TestTallDisplay(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		_, out := liveRun(t, rowUI{}, func(ctx context.Context, io *sealeye.IO, out *recorder) error {
			return io.Tasks(ctx, func(_ context.Context, list *sealeye.TaskList) error {
				rows := make([]*sealeye.Task, 30)
				for i := range rows {
					rows[i] = list.Add(strconv.Itoa(i))
				}

				for _, row := range rows[:4] {
					row.Done("")
				}

				for _, row := range rows[10:16] {
					row.Start()
				}

				time.Sleep(3 * tick)
				wantScreen(t, out, testHeight,
					"10 running 0/0", "11 running 0/0", "12 running 0/0", "13 running 0/0", "14 running 0/0",
					"15 running 0/0", "4 waiting 0/0", "5 waiting 0/0", "+22")

				return nil
			})
		})
		wantScreen(t, out, testHeight)
	})
}

// chattyUI ignores the size it is given.
type chattyUI struct{ rowUI }

func (chattyUI) Frame(sealeye.Frame) string { return strings.Repeat("line\n", 30) }

func TestFrameThatIsTooTallIsCut(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		_, out := liveRun(t, chattyUI{}, func(ctx context.Context, io *sealeye.IO, _ *recorder) error {
			return io.Do(ctx, "x", func(context.Context, *sealeye.Task) error { time.Sleep(3 * tick); return nil })
		})
		wantScreen(t, out, testHeight)
	})
}

func TestDisplayIsAlwaysCleared(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]func(){
		"returns": func() {},
		"panics":  func() { panic("boom") },
		"exits":   runtime.Goexit,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				var out *recorder

				done := make(chan struct{})

				go func() {
					defer close(done)
					defer func() { _ = recover() }()

					liveRun(t, rowUI{}, func(ctx context.Context, io *sealeye.IO, o *recorder) error {
						out = o

						return io.Tasks(ctx, func(_ context.Context, list *sealeye.TaskList) error {
							list.Add("stuck").Start()
							time.Sleep(2 * tick)
							end()

							return nil
						})
					})
				}()
				<-done

				before := out.count()

				wantScreen(t, out, testHeight)

				if cursorHidden(out.String()) {
					t.Error("the cursor is still hidden")
				}

				time.Sleep(5 * tick)

				if before < 2 || out.count() != before {
					t.Errorf("%d writes, then %d", before, out.count())
				}
			})
		})
	}
}

func TestSizeIsReadEachTime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var widths []int

		sizes := [][2]int{{80, 24}, {40, 24}, {0, 0}}
		ui := rowUI{seen: func(f sealeye.Frame) { widths = append(widths, f.Width) }}

		liveRunWith(t, ui, func(ctx context.Context, io *sealeye.IO, _ *recorder) error {
			return io.Do(ctx, "x", func(context.Context, *sealeye.Task) error {
				time.Sleep(3*tick + tick/2)

				return nil
			})
		}, func(inv *sealeye.Invocation) {
			next := 0
			inv.Size = func() (int, int) {
				size := sizes[min(next, len(sizes)-1)]
				next++

				return size[0], size[1]
			}
		})

		if !slices.Equal(widths, []int{78, 38, 78}) {
			t.Errorf("got %v", widths)
		}
	})
}

func TestFrameTimes(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var last sealeye.Frame

		ui := rowUI{seen: func(f sealeye.Frame) { last = f }}

		outcome, _ := liveRun(t, ui, func(ctx context.Context, io *sealeye.IO, _ *recorder) error {
			return io.Tasks(ctx, func(_ context.Context, list *sealeye.TaskList) error {
				early, late := list.Add("early"), list.Add("late")

				early.Start()
				time.Sleep(tick / 2)
				early.Done("5 files")
				late.Start()
				time.Sleep(tick)
				synctest.Wait()

				if last.Elapsed != tick || !last.Color || last.Rows[0].Elapsed != tick/2 ||
					last.Rows[0].Detail != "5 files" || last.Rows[1].Elapsed != tick/2 {
					t.Errorf("got %+v", last)
				}

				return errors.New("boom")
			})
		})
		if outcome.Code != 1 {
			t.Errorf("got %+v", outcome)
		}
	})
}
