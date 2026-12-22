package sealeye

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/term"
)

// Ask asks for a line of text. An empty line gives def. flag is the flag that
// supplies the same value, for the error when there is no terminal; leave it
// empty if there isn't one.
func (s *IO) Ask(ctx context.Context, question, def, flag string) (string, error) {
	prompt := question + ": "
	if def != "" {
		prompt = question + " [" + def + "]: "
	}

	answer, err := s.prompt(ctx, question, prompt, flag, s.readLine)
	if err != nil {
		return "", err
	}

	if answer == "" {
		return def, nil
	}

	return answer, nil
}

// Secret asks for a line of text without showing it on the terminal.
func (s *IO) Secret(ctx context.Context, question, flag string) (string, error) {
	file, ok := s.session.inv.Stdin.(*os.File)
	if ok && s.session.inv.Answer == nil && s.Interactive() && term.IsTerminal(int(file.Fd())) {
		show, err := hideInput(int(file.Fd()))
		if err != nil {
			return "", fmt.Errorf("hiding input: %w", err)
		}

		s.session.display.pause()

		defer func() {
			show()
			s.show("\n") // the newline that was typed wasn't shown
			s.session.display.resume(false)
		}()
	}

	return s.prompt(ctx, question, question+": ", flag, s.readLine)
}

// Confirm asks a yes or no question. An empty line means no. Any other answer
// asks again.
func (s *IO) Confirm(ctx context.Context, question, flag string) (bool, error) {
	for {
		answer, err := s.prompt(ctx, question, question+" [y/N]: ", flag, s.readLine)
		if err != nil {
			return false, err
		}

		switch strings.ToLower(strings.TrimSpace(answer)) {
		case "y", "yes":
			return true, nil
		case "n", "no", "":
			return false, nil
		}

		if s.session.inv.Answer != nil {
			return false, fmt.Errorf("answer %q to %q is not yes or no", answer, question)
		}
	}
}

// Choose asks for one of options, given as its number or its name; a name that
// is itself a number wins over the number. An empty or unknown answer asks
// again. flag is the flag that supplies the same value, as for Ask.
func (s *IO) Choose(ctx context.Context, question string, options []string, flag string) (string, error) {
	if len(options) == 0 {
		return "", fmt.Errorf("no choices to offer for %q", question)
	}

	ask := "Choose 1-" + strconv.Itoa(len(options)) + ": "
	if len(options) == 1 {
		ask = "Choose 1: "
	}

	var list strings.Builder

	list.WriteString(question + "\n")

	for i, option := range options {
		fmt.Fprintf(&list, "  %d) %s\n", i+1, option)
	}

	prompt := list.String() + ask

	for {
		answer, err := s.prompt(ctx, question, prompt, flag, s.readLine)
		if err != nil {
			return "", err
		}

		answer = strings.TrimSpace(answer)
		if i := slices.Index(options, answer); answer != "" && i >= 0 {
			return options[i], nil
		}

		if n, convErr := strconv.Atoi(answer); convErr == nil && n >= 1 && n <= len(options) {
			return options[n-1], nil
		}

		if s.session.inv.Answer != nil {
			return "", fmt.Errorf("answer %q to %q is not one of the choices", answer, question)
		}

		prompt = ask
	}
}

// prompt shows a question and returns the answer.
func (s *IO) prompt(
	ctx context.Context, question, prompt, flag string, read func(context.Context) (string, error),
) (string, error) {
	if answer := s.session.inv.Answer; answer != nil {
		text, ok := answer(question)
		if !ok {
			return "", fmt.Errorf("no answer for the question %q", question)
		}

		return text, nil
	}

	if !s.Interactive() {
		problem := fmt.Sprintf("cannot ask %q without a terminal", question)
		if flag != "" {
			problem += "; use --" + flag
		}

		return "", &UsageError{Problems: []string{problem}}
	}

	s.session.display.pause()
	s.show(prompt)

	text, err := read(ctx)
	s.session.display.resume(err == nil)

	if errors.Is(err, io.EOF) {
		return "", fmt.Errorf("input ended before %q was answered", question)
	}

	return text, err
}

// show writes part of a prompt, for which other output has to wait.
func (s *IO) show(text string) {
	if w, ok := s.Err.(*displayWriter); ok {
		w.direct(text)
	} else {
		fmt.Fprint(s.Err, text)
	}
}

func (s *IO) readLine(ctx context.Context) (string, error) {
	return await(ctx, func() (string, error) {
		line, err := s.lines.ReadString('\n')
		if errors.Is(err, io.EOF) && line != "" {
			err = nil // the last line may lack a newline
		}

		return strings.TrimRight(line, "\r\n"), err
	})
}

// await runs a blocking read, but gives up when ctx is cancelled. The read then
// stays blocked, which is harmless because the program is ending.
func await(ctx context.Context, read func() (string, error)) (string, error) {
	type result struct {
		text string
		err  error
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	done := make(chan result, 1)

	go func() {
		text, err := read()
		done <- result{text, err}
	}()

	select {
	case r := <-done:
		return r.text, r.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}
