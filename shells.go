package sealeye

import (
	"context"
	"fmt"
	"io"
	"strings"
)

// The names of the shells that completion supports.
const (
	shellBash = "bash"
	shellZsh  = "zsh"
	shellFish = "fish"
)

// answerShell writes what the shell may offer for a command line. The scripts in
// the folder scripts ask for it. args is the shell's name and then, for bash, the
// line up to the cursor and $COMP_WORDBREAKS; for the others, the words after the
// program's name. The last word is unfinished.
//
// The first line of the answer is ":files" to offer file names, or ":words" to
// offer the lines that follow.
func (s *session) answerShell(ctx context.Context, streams *IO, args []string) error {
	shell, words, err := shellWords(args)
	if err != nil {
		return err
	}

	line := func(c candidate) (string, bool) { return c.value + "\t" + c.help, true }

	switch shell {
	case shellZsh:
		line = zshLine
	case shellBash:
		var (
			head  string
			quote rune
		)

		words, head, quote = splitBash(args[1], args[2])
		words = words[1:] // without the program
		line = bashLine(words, head, quote)
	}

	var found completion
	if len(words) > 0 {
		found, err = s.complete(ctx, streams, words)
	}

	var answer strings.Builder

	if found.files {
		answer.WriteString(":files\n")
	} else {
		answer.WriteString(":words\n")
	}

	for _, c := range found.candidates {
		if text, ok := line(c); ok {
			answer.WriteString(text + "\n")
		}
	}

	if _, writeErr := io.WriteString(streams.Out, answer.String()); writeErr != nil {
		return fmt.Errorf("writing completions: %w", writeErr)
	}

	return err
}

func shellWords(args []string) (string, []string, error) {
	const bashArgs = 3

	if len(args) == 0 {
		return "", nil, Usagef("%s needs a shell", completeCommand)
	}

	shell, words := args[0], args[1:]

	switch {
	case shell != shellBash && shell != shellZsh && shell != shellFish:
		return "", nil, Usagef("%s doesn't know the shell %q", completeCommand, shell)
	case len(words) == 0, shell == shellBash && len(args) != bashArgs:
		return "", nil, Usagef("%s %s needs a command line", completeCommand, shell)
	}

	return shell, words, nil
}

func zshLine(c candidate) (string, bool) {
	text := strings.NewReplacer(`\`, `\\`, ":", `\:`).Replace(c.value)
	if c.help != "" {
		text += ":" + c.help
	}

	return text, true
}

// bashLine returns a function that writes a candidate the way readline needs it:
// only the part that replaces text, quoted like the rest of the word. Bash doesn't
// leave out the values that don't fit.
func bashLine(words []string, head string, quote rune) func(candidate) (string, bool) {
	return func(c candidate) (string, bool) {
		if !strings.HasPrefix(c.value, words[len(words)-1]) {
			return "", false
		}

		return quoteBash(c.value[len(head):], quote), true
	}
}

// bashSpecial and bashSpecialQuoted are the characters that need a backslash
// outside quotes and inside double quotes.
const (
	bashSpecial       = " '\"\\$`&|;<>()*?[]{}!#~"
	bashSpecialQuoted = "\"\\$`"
)

func quoteBash(text string, quote rune) string {
	special := bashSpecial

	switch quote {
	case '"':
		special = bashSpecialQuoted
	case '\'':
		return text
	}

	var quoted strings.Builder

	for _, r := range text {
		if strings.ContainsRune(special, r) {
			quoted.WriteByte('\\')
		}

		quoted.WriteRune(r)
	}

	return quoted.String()
}

// splitBash splits a line into words as bash does, without expanding anything.
// The last word may be unfinished or empty. Readline replaces only the end of that
// word: the second result, the head, is the part before it, up to the last character in breaks that isn't
// quoted. The third is the quote that is still open, or 0.
func splitBash(line, breaks string) ([]string, string, rune) {
	var (
		words           []string
		word            strings.Builder
		head            string
		quote           rune
		inside, escaped bool // in a word; after a backslash
	)

	for _, r := range line {
		switch {
		case escaped:
			if quote == '"' && !strings.ContainsRune(bashSpecialQuoted, r) {
				word.WriteByte('\\') // an ordinary character there
			}

			word.WriteRune(r)

			escaped = false
		case r == '\\' && quote != '\'':
			escaped, inside = true, true
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(r)
		case r == '\'' || r == '"':
			quote, inside = r, true
		case strings.ContainsRune(" \t\n", r):
			if inside {
				words = append(words, word.String())
				word.Reset()

				head, inside = "", false
			}
		default:
			word.WriteRune(r)

			inside = true

			if strings.ContainsRune(breaks, r) {
				head = word.String()
			}
		}
	}

	return append(words, word.String()), head, quote
}
