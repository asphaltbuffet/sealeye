package sealeye_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

// completeDir returns a new home folder with the program in bin, two files to
// complete, and the script for a shell.
func completeDir(t *testing.T, shell string) (string, string) {
	t.Helper()

	binary, err := buildCompleteApp()
	if err != nil {
		t.Fatal(err)
	}

	script, err := exec.Command(binary, "completion", shell).Output()
	if err != nil {
		t.Fatal(err)
	}

	home := t.TempDir()
	work := filepath.Join(home, "work")

	for _, dir := range []string{"bin", "functions", "work/src"} {
		if err = os.MkdirAll(filepath.Join(home, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	if err = os.Link(binary, filepath.Join(home, "bin", "complete-app")); err != nil {
		t.Fatal(err)
	}

	for name, text := range map[string]string{
		"functions/_complete-app": string(script), "work/fi le.txt": "", "work/src/one.txt": "",
	} {
		if err = os.WriteFile(filepath.Join(home, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return home, work
}

type shellCase struct {
	typed string // \t is the Tab key
	want  string // the input that the command gets: site, file and name
	// hidden leaves the program out of PATH, so the script must find it as typed.
	hidden bool
}

var shellCases = []shellCase{ //nolint:gochecknoglobals // a table for two tests
	{typed: "complete-app pick --si\tnor\t", want: `{"north-pier" "" ""}`},
	{typed: "complete-app pick --site=nor\t", want: `{"north-pier" "" ""}`},
	{typed: "complete-app pick --site kelp\t", want: `{"kelp point" "" ""}`},
	{typed: "complete-app pick --site \"kelp\t", want: `{"kelp point" "" ""}`},
	{typed: "complete-app pick --site 'kelp\t", want: `{"kelp point" "" ""}`},
	{typed: "complete-app pick --site kelp\\ p\t", want: `{"kelp point" "" ""}`},
	{typed: "complete-app pick --site a:\t", want: `{"a:b" "" ""}`},
	{typed: "complete-app pick --site=a\t", want: `{"a:b" "" ""}`},
	{typed: "complete-app pick --site \\$\t", want: `{"$(touch pwned)" "" ""}`},
	{typed: "complete-app pick --name '$(touch pwned)' --site nor\t", want: `{"north-pier" "" "$(touch pwned)"}`},
	{typed: "complete-app pick --file fi\t", want: `{"" "fi le.txt" ""}`},
	{typed: "complete-app pick --file=fi\t", want: `{"" "fi le.txt" ""}`},
	{typed: "complete-app pick --site w\t", want: `{"w'$(touch pwned)'w" "" ""}`},
	{typed: "complete-app pick --site 'w\t", want: `{"w'$(touch pwned)'w" "" ""}`},
	{typed: "complete-app pick --site \"w\t", want: `{"w'$(touch pwned)'w" "" ""}`},
	{typed: "complete-app pick --site north\"-p\t", want: `{"north-pier" "" ""}`},
	{typed: "complete-app pick --name x < sr\to\t", want: `{"" "" "x"}`},
	{typed: "complete-app pick --name x --noisy l\t", want: `{"" "" "x"}`},
	{typed: "complete-app pick --name fi\t", want: `{"" "" "fi"}`},
	{typed: "echo hi; complete-app pick --site nor\t", want: `{"north-pier" "" ""}`},
	{typed: "../bin/complete-app pick --site nor\t", want: `{"north-pier" "" ""}`, hidden: true},
	{typed: "~/bin/complete-app pick --site nor\t", want: `{"north-pier" "" ""}`, hidden: true},
}

func TestShells(t *testing.T) {
	t.Parallel()

	for name, shell := range map[string]struct {
		setup string
		args  []string
		cases []shellCase
	}{
		"bash": {"source ~/functions/_complete-app", []string{"--norc", "--noprofile", "-i"}, shellCases},
		"zsh": {
			"autoload -U compinit; compinit -u -D; source ~/functions/_complete-app",
			[]string{"-f", "-i"}, shellCases,
		},
		"zsh with fpath": {
			"fpath=(~/functions $fpath); autoload -U compinit; compinit -u -D",
			[]string{"-f", "-i"}, shellCases[:2],
		},
	} {
		for _, tt := range shell.cases {
			t.Run(name+" "+tt.typed, func(t *testing.T) {
				t.Parallel()

				program, _, _ := strings.Cut(name, " ")
				path := needs(t, program)
				home, work := completeDir(t, program)

				out, user := startShell(t, home, work, tt.hidden, append([]string{path}, shell.args...))

				// A global zshenv may have replaced PATH. The line is sourced from a file,
				// because a terminal drops what is typed past 4095 bytes and PATH can be long.
				pathFile := filepath.Join(home, "path.sh")
				if err := os.WriteFile(
					pathFile,
					[]byte("export PATH='"+shellPath(home, tt.hidden)+"'\n"),
					0o600,
				); err != nil {
					t.Fatal(err)
				}

				send(t, user, "source ~/path.sh; "+shell.setup+"; echo ready-$((1+1))\r")
				waitFor(t, out, "ready-2")
				send(t, user, tt.typed+"\r")
				waitFor(t, out, "RAN "+tt.want)

				if _, err := os.Stat(filepath.Join(work, "pwned")); err == nil {
					t.Error("the shell ran text from the line or a suggestion")
				}
			})
		}
	}
}

func shellPath(home string, hidden bool) string {
	path := os.Getenv("PATH")
	if !hidden {
		path = filepath.Join(home, "bin") + ":" + path
	}

	return path
}

func shellEnv(home string, hidden bool) []string {
	return []string{"PATH=" + shellPath(home, hidden), "HOME=" + home, "TERM=xterm", "PS1=$ "}
}

// startShell runs a shell that believes a person is typing.
func startShell(t *testing.T, home, work string, hidden bool, command []string) (*recorder, *os.File) {
	t.Helper()

	user, terminal := openTerminal(t)

	size := &unix.Winsize{Row: 40, Col: 200}
	if err := unix.IoctlSetWinsize(int(terminal.Fd()), unix.TIOCSWINSZ, size); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(command[0], command[1:]...)
	cmd.Dir, cmd.Env = work, shellEnv(home, hidden)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = terminal, terminal, terminal
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}

	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	return listen(user), user
}

func send(t *testing.T, user *os.File, keys string) {
	t.Helper()

	if _, err := user.WriteString(keys); err != nil {
		t.Fatal(err)
	}
}

func TestFish(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		line   string
		want   []string
		hidden bool
	}{
		{line: "complete-app pick --si", want: []string{"--site"}},
		{line: "complete-app pick --site nor", want: []string{"north-pier"}},
		{line: "complete-app pick --site=nor", want: []string{"--site=north-pier"}},
		{line: "complete-app pick --site kelp", want: []string{"kelp point"}},
		{line: `complete-app pick --site "kelp`, want: []string{"kelp point"}},
		{line: `complete-app pick --site kelp\ p`, want: []string{"kelp point"}},
		{line: "complete-app pick --site a:", want: []string{"a:b"}},
		{line: "complete-app pick --name '$(touch pwned)' --site nor", want: []string{"north-pier"}},
		{line: "complete-app pick --file fi", want: []string{"fi le.txt"}},
		{line: "complete-app pick --file=sr", want: []string{"--file=src/"}},
		{line: "complete-app pick --name fi"},
		{line: "echo hi; complete-app pick --site nor", want: []string{"north-pier"}},
		{line: "../bin/complete-app pick --site nor", want: []string{"north-pier"}, hidden: true},
		{line: "~/bin/complete-app pick --site nor", want: []string{"north-pier"}, hidden: true},
	} {
		t.Run(tt.line, func(t *testing.T) {
			t.Parallel()

			fish := needs(t, "fish")
			home, work := completeDir(t, "fish")

			cmd := exec.Command(fish, "--no-config", "-c", "source ~/functions/_complete-app; complete -C $LINE")
			cmd.Dir, cmd.Env = work, append(shellEnv(home, tt.hidden), "LINE="+tt.line)

			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}

			var got []string

			for line := range strings.Lines(string(out)) {
				value, _, _ := strings.Cut(strings.TrimSpace(line), "\t")
				got = append(got, value)
			}

			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}

			if _, err = os.Stat(filepath.Join(work, "pwned")); err == nil {
				t.Error("the shell ran text from the line")
			}
		})
	}
}
