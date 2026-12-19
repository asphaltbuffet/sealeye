package sealeye_test

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// onPty starts the test program on a new terminal. It returns what the terminal
// receives, and a file to type on.
func onPty(t *testing.T, env, command string) (*exec.Cmd, *recorder, *os.File) {
	t.Helper()

	user, terminal := openTerminal(t)

	size := &unix.Winsize{Row: testHeight, Col: testWidth}
	if err := unix.IoctlSetWinsize(int(terminal.Fd()), unix.TIOCSWINSZ, size); err != nil {
		t.Fatal(err)
	}

	cmd, _ := mainApp(t, env, command)
	cmd.Env = []string{"TERM=xterm", "NO_COLOR=", env}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = terminal, terminal, terminal

	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	return cmd, listen(user), user
}

// listen records what a terminal receives.
func listen(user *os.File) *recorder {
	out := new(recorder)

	go func() {
		buf := make([]byte, 1024)

		for {
			n, err := user.Read(buf)
			_, _ = out.Write(buf[:n])

			if err != nil {
				return
			}
		}
	}()

	return out
}

func waitFor(t *testing.T, out *recorder, text string) {
	t.Helper()

	for range 500 {
		if strings.Contains(out.String(), text) {
			return
		}

		time.Sleep(10 * time.Millisecond)
	}

	t.Fatalf("%q did not appear in %q", text, out.String())
}

// finish waits for the program and checks its exit code and the final screen.
func finish(t *testing.T, cmd *exec.Cmd, out *recorder, code int, want ...string) {
	t.Helper()

	stop := time.AfterFunc(10*time.Second, func() { _ = cmd.Process.Kill() })
	defer stop.Stop()

	if err := cmd.Wait(); exitCode(err) != code {
		t.Errorf("%v, want exit code %d", err, code)
	}

	for range 100 { // the last output may still be on its way
		if !cursorHidden(out.String()) && slices.Equal(screen(t, out.String(), testHeight), want) {
			return
		}

		time.Sleep(10 * time.Millisecond)
	}

	wantScreen(t, out, testHeight, want...)

	if cursorHidden(out.String()) {
		t.Error("the cursor is still hidden")
	}
}

func TestProgressOnARealTerminal(t *testing.T) {
	t.Parallel()

	for env, coloured := range map[string]bool{"NO_COLOR=": true, "NO_COLOR=1": false} {
		t.Run(env, func(t *testing.T) {
			t.Parallel()

			cmd, out, _ := onPty(t, env, "load")
			finish(t, cmd, out, 0, "result")

			got := out.String()
			if !strings.Contains(got, "\x1b[K") || strings.Contains(got, "\x1b[36m") != coloured {
				t.Errorf("got %q", got)
			}
		})
	}
}

func TestPlainTerminals(t *testing.T) {
	t.Parallel()

	for _, env := range []string{"TERM=dumb", "DEMO_PLAIN=1"} {
		t.Run(env, func(t *testing.T) {
			t.Parallel()

			cmd, out, _ := onPty(t, env, "load")
			finish(t, cmd, out, 0, "Loading", "Loading: done", "result")
		})
	}
}

func TestInterruptedProgress(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"load-until-cancelled", "load-forever"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cmd, out, _ := onPty(t, "", name)
			waitFor(t, out, "⠙") // drawn
			interrupt(t, cmd)

			if name == "load-until-cancelled" {
				finish(t, cmd, out, 130)

				return
			}

			waitFor(t, out, "ignoring")
			time.Sleep(150 * time.Millisecond) // drawn again by now
			interrupt(t, cmd)
			finish(t, cmd, out, 130, "ignoring")
		})
	}
}

func TestSecretDuringProgress(t *testing.T) {
	t.Parallel()

	cmd, out, user := onPty(t, "", "load-secret")
	waitFor(t, out, "Token: ")
	time.Sleep(250 * time.Millisecond) // long enough for a stray redraw

	if _, err := user.WriteString("s3cret\n"); err != nil {
		t.Fatal(err)
	}

	finish(t, cmd, out, 0, "Token: ", "6 characters")

	if strings.Contains(out.String(), "s3cret") {
		t.Errorf("the secret was shown: %q", out.String())
	}
}

// A terminal shows ^C where the cursor is, which must not push a full row up.
func TestInterruptKeyOnAFullRow(t *testing.T) {
	t.Parallel()

	cmd, out, user := onPty(t, "", "load-long-label")
	waitFor(t, out, "⠙")

	if _, err := user.WriteString("\x03"); err != nil {
		t.Fatal(err)
	}

	waitFor(t, out, "^C")
	interrupt(t, cmd) // the test's terminal doesn't control the program
	finish(t, cmd, out, 130)
}
