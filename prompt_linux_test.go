package sealeye_test

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/asphaltbuffet/sealeye"
)

func TestSecretOnATerminal(t *testing.T) {
	t.Parallel()

	const endOfInput = "\x04"

	for name, tt := range map[string]struct{ typed, want, problem string }{
		"line":                 {"s3cret\n", "s3cret", ""},
		"ended after text":     {"s3cret" + endOfInput + endOfInput, "s3cret", ""},
		"ended before any":     {endOfInput, "", "input ended"},
		"nothing but a return": {"\n", "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			user, terminal := openTerminal(t)

			// Type only once the question is showing, as a person would.
			typed := false
			streams := sealeye.NewIO(sealeye.Invocation{
				Stdin: terminal, StdinTTY: true, StderrTTY: true,
				Stderr: writerFunc(func() {
					if !typed {
						typed = true
						_, _ = user.WriteString(tt.typed)
					}
				}),
			})

			type answer struct {
				text string
				err  error
			}

			done := make(chan answer, 1)

			go func() {
				text, err := streams.Secret(t.Context(), "Token", "")
				done <- answer{text, err}
			}()

			var got answer

			select {
			case got = <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("still waiting")
			}

			if got.text != tt.want || (got.err == nil) != (tt.problem == "") {
				t.Errorf("got %q, %v", got.text, got.err)
			}

			if got.err != nil && !strings.Contains(got.err.Error(), tt.problem) {
				t.Errorf("got %v", got.err)
			}

			echoed := make([]byte, 64)
			_ = user.SetReadDeadline(time.Now().Add(50 * time.Millisecond))

			if n, err := user.Read(echoed); !errors.Is(err, os.ErrDeadlineExceeded) {
				t.Errorf("the terminal showed %q, %v", echoed[:n], err)
			}

			settings, err := unix.IoctlGetTermios(int(terminal.Fd()), unix.TCGETS)
			if err != nil || settings.Lflag&unix.ECHO == 0 {
				t.Errorf("echo was not turned back on: %v", err)
			}
		})
	}
}
