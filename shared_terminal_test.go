package sealeye_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/asphaltbuffet/sealeye"
)

func TestOutputAppearsAboveTheDisplay(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		_, out := liveRun(t, rowUI{}, func(ctx context.Context, io *sealeye.IO, out *recorder) error {
			return io.Do(ctx, "Load", func(context.Context, *sealeye.Task) error {
				io.Status("zero") // nothing is drawn yet
				time.Sleep(tick + tick/2)
				io.Status("one")
				io.Warn("two")
				fmt.Fprint(io.Err, "thr")
				wantScreen(t, out, testHeight, "zero", "one", "warning: two", "Load running 0/0")

				fmt.Fprint(io.Err, "ee\nfour")
				fmt.Fprintln(io.Out, "five")
				wantScreen(t, out, testHeight,
					"zero", "one", "warning: two", "three", "five", "Load running 0/0")
				time.Sleep(2 * tick)

				return nil
			})
		})
		wantScreen(t, out, testHeight, "zero", "one", "warning: two", "three", "five", "four")
	})
}

func TestUnfinishedLineBeforeTheDisplayIsKept(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		_, out := liveRun(t, rowUI{}, func(ctx context.Context, io *sealeye.IO, out *recorder) error {
			fmt.Fprint(io.Err, "Working...")

			return io.Do(ctx, "Load", func(context.Context, *sealeye.Task) error {
				time.Sleep(3*tick + tick/2)
				wantScreen(t, out, testHeight, "Working...", "Load running 0/0")

				return nil
			})
		})
		wantScreen(t, out, testHeight, "Working...")
	})
}

func TestPipedResultIsNotHeld(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		piped := new(recorder)

		_, out := liveRunWith(t, rowUI{}, func(ctx context.Context, io *sealeye.IO, out *recorder) error {
			return io.Do(ctx, "Load", func(context.Context, *sealeye.Task) error {
				time.Sleep(tick + tick/2)

				before := out.count()
				fmt.Fprint(io.Out, "part")

				if piped.String() != "part" || out.count() != before {
					t.Errorf("piped %q, and %d writes to the terminal", piped.String(), out.count()-before)
				}

				return nil
			})
		}, func(inv *sealeye.Invocation) { inv.Stdout, inv.StdoutTTY = piped, false })
		wantScreen(t, out, testHeight)
	})
}

func TestPromptPausesTheDisplay(t *testing.T) {
	t.Parallel()

	ask := func(ctx context.Context, io *sealeye.IO) (string, error) { return io.Ask(ctx, "Name", "", "") }

	for name, tt := range map[string]struct {
		prompt   func(context.Context, *sealeye.IO) (string, error)
		typed    string // nothing means that the run is cancelled
		question string
	}{
		"ask":       {ask, "yes", "Name: "},
		"cancelled": {ask, "", "Name: "},
		"confirm": {func(ctx context.Context, io *sealeye.IO) (string, error) {
			ok, err := io.Confirm(ctx, "Sure?", "")

			return map[bool]string{true: "yes"}[ok], err
		}, "yes", "Sure? [y/N]: "},
		"secret": {func(ctx context.Context, io *sealeye.IO) (string, error) {
			return io.Secret(ctx, "Token", "")
		}, "yes", "Token: "},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				keyboard, typing := io.Pipe()
				defer typing.Close()

				liveRunWith(t, rowUI{}, func(ctx context.Context, io *sealeye.IO, out *recorder) error {
					ctx, cancel := context.WithCancel(ctx)
					defer cancel()

					return io.Do(ctx, "Load", func(ctx context.Context, _ *sealeye.Task) error {
						time.Sleep(tick + tick/2)

						go func() {
							time.Sleep(2 * time.Second)
							wantScreen(t, out, testHeight, tt.question)

							if tt.typed == "" {
								cancel()

								return
							}

							_, _ = out.Write([]byte(tt.typed + "\n")) // the terminal's echo
							_, _ = typing.Write([]byte(tt.typed + "\n"))
						}()

						got, err := tt.prompt(ctx, io)
						if got != tt.typed || (err != nil) != (tt.typed == "") {
							t.Errorf("got %q, %v", got, err)
						}

						time.Sleep(tick + tick/2)
						wantScreen(t, out, testHeight, tt.question+tt.typed, "Load running 0/0")

						return nil
					})
				}, func(inv *sealeye.Invocation) { inv.Stdin = keyboard })
			})
		})
	}
}

func TestWriteErrorWhileLive(t *testing.T) {
	t.Parallel()

	for _, text := range []string{"line\n", "held until the end"} {
		t.Run(text, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				outcome, out := liveRunWith(t, rowUI{}, func(ctx context.Context, io *sealeye.IO, _ *recorder) error {
					return io.Do(ctx, "Load", func(context.Context, *sealeye.Task) error {
						time.Sleep(tick + tick/2)
						fmt.Fprint(io.Out, text)

						return nil
					})
				}, func(inv *sealeye.Invocation) { inv.Stdout = brokenWriter{} })

				if outcome.Code != 1 || outcome.Err == nil {
					t.Errorf("got %+v", outcome)
				}

				wantScreen(t, out, testHeight, "demo: writing output: disk full")
			})
		})
	}
}

func TestLongTextWhileLive(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var want []string
		for i := range 50 {
			want = append(want, fmt.Sprint("line ", i))
		}

		_, out := liveRun(t, rowUI{}, func(ctx context.Context, io *sealeye.IO, _ *recorder) error {
			return io.Do(ctx, "Load", func(context.Context, *sealeye.Task) error {
				time.Sleep(tick + tick/2)
				fmt.Fprintln(io.Out, strings.Join(want[:30], "\n"))
				time.Sleep(tick)
				fmt.Fprintln(io.Err, strings.Join(want[30:], "\n"))

				return errors.New("boom")
			})
		})
		wantScreen(t, out, testHeight, append(want, "demo: boom")...)
	})
}

func TestOutputDuringAPromptWaits(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		typed string // nothing means that the run is cancelled
		live  bool
		want  []string
	}{
		"answered":   {"yes", true, []string{"Name: yes", "b downloaded", "par"}},
		"cancelled":  {"", true, []string{"Name: ", "b downloaded", "par"}},
		"no display": {"yes", false, []string{"Name: yes", "b downloaded", "par"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				keyboard, typing := io.Pipe()
				defer typing.Close()

				_, out := liveRunWith(t, rowUI{}, func(ctx context.Context, io *sealeye.IO, out *recorder) error {
					ctx, cancel := context.WithCancel(ctx)
					defer cancel()

					ask := func(ctx context.Context, _ *sealeye.Task) error {
						go func() {
							time.Sleep(time.Second)
							io.Status("b downloaded")
							fmt.Fprint(io.Err, "par")

							// Another display that ends must not release the text early.
							_ = io.Do(ctx, "other", func(context.Context, *sealeye.Task) error { return nil })

							time.Sleep(time.Second)
							wantScreen(t, out, testHeight, "Name: ")

							if tt.typed == "" {
								cancel()

								return
							}

							_, _ = out.Write([]byte(tt.typed + "\n"))
							_, _ = typing.Write([]byte(tt.typed + "\n"))
						}()

						_, _ = io.Ask(ctx, "Name", "", "")

						return nil
					}

					if tt.live {
						return io.Do(ctx, "Load", ask)
					}

					return ask(ctx, nil)
				}, func(inv *sealeye.Invocation) { inv.Stdin = keyboard })
				wantScreen(t, out, testHeight, tt.want...)
			})
		})
	}
}

func TestUnfinishedLineComesBeforeAQuestion(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		_, out := liveRunWith(t, rowUI{}, func(ctx context.Context, io *sealeye.IO, _ *recorder) error {
			return io.Do(ctx, "Load", func(ctx context.Context, _ *sealeye.Task) error {
				fmt.Fprint(io.Err, "First: ")
				_, err := io.Ask(ctx, "Name", "", "")

				return err
			})
		}, func(inv *sealeye.Invocation) { inv.Stdin = strings.NewReader("yes\n") })
		wantScreen(t, out, testHeight, "First: Name: ")
	})
}

func TestLongLineIsHeldQuickly(t *testing.T) {
	t.Parallel()

	const writes = 10_000

	piece := strings.Repeat("x", 100)
	began := time.Now()

	liveRun(t, rowUI{}, func(ctx context.Context, io *sealeye.IO, _ *recorder) error {
		return io.Do(ctx, "Load", func(context.Context, *sealeye.Task) error {
			for range writes {
				fmt.Fprint(io.Err, piece)
			}

			return nil
		})
	})

	if took := time.Since(began); took > time.Second { // a few ms, unless each write rescans the line
		t.Errorf("took %v", took)
	}
}
