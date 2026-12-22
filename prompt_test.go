package sealeye_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

// terminal returns an IO whose user types the given text, and what they see.
func terminal(typed string) (*sealeye.IO, *bytes.Buffer) {
	var shown bytes.Buffer

	return sealeye.NewIO(sealeye.Invocation{
		Stdin: strings.NewReader(typed), Stderr: &shown, StdinTTY: true, StderrTTY: true,
	}), &shown
}

func TestAsk(t *testing.T) {
	t.Parallel()

	tests := map[string]struct{ typed, def, want, shown string }{
		"answer":            {"py\n", "go", "py", "Default language [go]: "},
		"empty line":        {"\n", "go", "go", "Default language [go]: "},
		"windows line":      {"py\r\n", "go", "py", "Default language [go]: "},
		"no default":        {"py\n", "", "py", "Default language: "},
		"ends without line": {"py", "go", "py", "Default language [go]: "},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			streams, shown := terminal(tt.typed)

			got, err := streams.Ask(t.Context(), "Default language", tt.def, "lang")
			if err != nil || got != tt.want || shown.String() != tt.shown {
				t.Errorf("got %q, %v after %q", got, err, shown)
			}
		})
	}
}

func TestPromptAtEndOfInput(t *testing.T) {
	t.Parallel()

	streams, _ := terminal("")
	if got, err := streams.Ask(
		t.Context(),
		"Name",
		"go",
		"name",
	); err == nil ||
		!strings.Contains(err.Error(), "input ended") {
		t.Errorf("Ask: got %q, %v", got, err)
	}

	if _, err := streams.Confirm(
		t.Context(),
		"Sure?",
		"yes",
	); err == nil ||
		!strings.Contains(err.Error(), "input ended") {
		t.Errorf("Confirm: got %v", err)
	}
}

func TestConfirm(t *testing.T) {
	t.Parallel()

	const ask = "Overwrite? [y/N]: "

	tests := map[string]struct {
		typed string
		want  bool
		shown string
	}{
		"y":             {"y\n", true, ask},
		"YES":           {"YES\n", true, ask},
		"n":             {"n\n", false, ask},
		"No":            {"No\n", false, ask},
		"default is no": {"\n", false, ask},
		"asks again":    {"maybe\ny\n", true, ask + ask},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			streams, shown := terminal(tt.typed)

			got, err := streams.Confirm(t.Context(), "Overwrite?", "force")
			if err != nil || got != tt.want || shown.String() != tt.shown {
				t.Errorf("got %v, %v after %q", got, err, shown)
			}
		})
	}
}

func TestPromptsShareInput(t *testing.T) {
	t.Parallel()

	streams, _ := terminal("one\ntwo\nrest")

	first, err1 := streams.Ask(t.Context(), "First", "", "")
	second, err2 := streams.Secret(t.Context(), "Second", "")
	rest, err3 := io.ReadAll(streams.In)

	if err := errors.Join(err1, err2, err3); err != nil {
		t.Fatal(err)
	}

	if first != "one" || second != "two" || string(rest) != "rest" {
		t.Errorf("got %q, %q, %q", first, second, rest)
	}
}

func TestPromptIsShownWhenQuiet(t *testing.T) {
	t.Parallel()

	app := handlerApp(func(ctx context.Context, io *sealeye.IO) (sealeye.None, error) {
		_, err := io.Ask(ctx, "Name", "", "name")

		return sealeye.None{}, err
	})

	inv := args("do -qq")
	inv.Stdin, inv.StdinTTY, inv.StderrTTY = strings.NewReader("x\n"), true, true

	invoke(t, app, inv).want(t, 0, "", "Name: ")
}

func TestPromptsNeedATerminal(t *testing.T) {
	t.Parallel()

	streams := sealeye.NewIO(sealeye.Invocation{Stdin: strings.NewReader("y\n")})

	_, err := streams.Confirm(t.Context(), "Overwrite?", "force")
	wantProblems(t, err, `cannot ask "Overwrite?" without a terminal; use --force`)

	_, err = streams.Ask(t.Context(), "Name", "", "")
	wantProblems(t, err, `cannot ask "Name" without a terminal`)

	_, err = streams.Secret(t.Context(), "Token", "token")
	wantProblems(t, err, `cannot ask "Token" without a terminal; use --token`)
}

func TestAnswers(t *testing.T) {
	t.Parallel()

	answers := map[string]string{"Name": "ada", "Empty": "", "Token": "s3cret", "Sure?": "yes", "Odd?": "perhaps"}
	streams := sealeye.NewIO(sealeye.Invocation{
		Stdin:  strings.NewReader("unread"),
		Answer: func(question string) (string, bool) { a, ok := answers[question]; return a, ok },
	})

	if !streams.Interactive() {
		t.Error("answers should count as a person")
	}

	name, err1 := streams.Ask(t.Context(), "Name", "", "")
	empty, err2 := streams.Ask(t.Context(), "Empty", "default", "")
	token, err3 := streams.Secret(t.Context(), "Token", "")
	sure, err4 := streams.Confirm(t.Context(), "Sure?", "")

	if err := errors.Join(err1, err2, err3, err4); err != nil {
		t.Fatal(err)
	}

	if name != "ada" || empty != "default" || token != "s3cret" || !sure {
		t.Errorf("got %q %q %q %v", name, empty, token, sure)
	}

	if _, err := streams.Ask(t.Context(), "Other", "x", ""); err == nil || !strings.Contains(err.Error(), `"Other"`) {
		t.Errorf("unanswered: %v", err)
	}

	if _, err := streams.Confirm(t.Context(), "Odd?", ""); err == nil || !strings.Contains(err.Error(), `"perhaps"`) {
		t.Errorf("bad answer: %v", err)
	}

	if rest, _ := io.ReadAll(streams.In); string(rest) != "unread" {
		t.Errorf("stdin was read: %q", rest)
	}
}

func TestPromptStopsWhenCancelled(t *testing.T) {
	t.Parallel()

	reader, writer := io.Pipe()
	defer writer.Close()

	ctx, cancel := context.WithCancel(t.Context())
	streams := sealeye.NewIO(sealeye.Invocation{
		Stdin: reader, Stderr: writerFunc(cancel), StdinTTY: true, StderrTTY: true,
	})

	if _, err := streams.Ask(ctx, "Name", "", ""); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

// writerFunc runs a function when something is written.
type writerFunc func()

func (f writerFunc) Write(p []byte) (int, error) {
	f()

	return len(p), nil
}

func TestChoose(t *testing.T) {
	t.Parallel()

	const list = "Which site?\n  1) north-pier\n  2) harbor-mouth\nChoose 1-2: "

	sites := []string{"north-pier", "harbor-mouth"}
	tests := map[string]struct{ typed, want, shown string }{
		"number":       {"2\n", "harbor-mouth", list},
		"name":         {"north-pier\n", "north-pier", list},
		"empty asks":   {"\n1\n", "north-pier", list + "Choose 1-2: "},
		"unknown asks": {"9\nnope\n2\n", "harbor-mouth", list + "Choose 1-2: Choose 1-2: "},
		"spaces":       {" 2 \n", "harbor-mouth", list},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			streams, shown := terminal(tt.typed)

			got, err := streams.Choose(t.Context(), "Which site?", sites, "site")
			if err != nil || got != tt.want || shown.String() != tt.shown {
				t.Errorf("got %q, %v after %q", got, err, shown)
			}
		})
	}
}

func TestChooseNameBeatsNumber(t *testing.T) {
	t.Parallel()

	streams, _ := terminal("1\n")

	got, err := streams.Choose(t.Context(), "Which?", []string{"3", "2", "1"}, "")
	if err != nil || got != "1" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestChooseErrors(t *testing.T) {
	t.Parallel()

	streams := sealeye.NewIO(sealeye.Invocation{Stdin: strings.NewReader("1\n")})

	_, err := streams.Choose(t.Context(), "Which site?", []string{"a"}, "site")
	wantProblems(t, err, `cannot ask "Which site?" without a terminal; use --site`)

	if _, err = streams.Choose(t.Context(), "Which site?", nil, "site"); err == nil ||
		!strings.Contains(err.Error(), "no choices") {
		t.Errorf("empty list: %v", err)
	}

	tty, _ := terminal("")
	if _, err = tty.Choose(t.Context(), "Which?", []string{"a"}, ""); err == nil ||
		!strings.Contains(err.Error(), "input ended") {
		t.Errorf("end of input: %v", err)
	}
}

func TestChooseAnswers(t *testing.T) {
	t.Parallel()

	answers := map[string]string{"Good?": "2", "Named?": "a", "Bad?": "9"}
	streams := sealeye.NewIO(sealeye.Invocation{
		Answer: func(q string) (string, bool) { a, ok := answers[q]; return a, ok },
	})

	for q, want := range map[string]string{"Good?": "b", "Named?": "a"} {
		if got, err := streams.Choose(t.Context(), q, []string{"a", "b"}, ""); err != nil || got != want {
			t.Errorf("%s: got %q, %v", q, got, err)
		}
	}

	if _, err := streams.Choose(t.Context(), "Bad?", []string{"a", "b"}, ""); err == nil ||
		!strings.Contains(err.Error(), `"9"`) {
		t.Errorf("bad answer: %v", err)
	}
}

func TestChooseEmptyAnswerNeverMatchesAName(t *testing.T) {
	t.Parallel()

	streams, _ := terminal("\n2\n")

	got, err := streams.Choose(t.Context(), "Which?", []string{"", "a"}, "")
	if err != nil || got != "a" {
		t.Errorf("typed: got %q, %v", got, err)
	}

	answering := sealeye.NewIO(sealeye.Invocation{Answer: func(string) (string, bool) { return "", true }})
	if _, err = answering.Choose(t.Context(), "Which?", []string{"", "a"}, ""); err == nil {
		t.Error("an empty answer should be an error")
	}
}
