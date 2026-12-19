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
// line up to the cursor and the part of it that the answer replaces; for the others, the words after the
// program's name. The last word is unfinished.
//
// The first line of the answer is ":files" to offer file names, or ":words" to
// offer the lines that follow.
func (s *session) answerShell(ctx context.Context, streams *IO, args []string) error {
	shell, words, err := shellWords(args)
	if err != nil {
		return err
	}

	var found completion

	line := func(c candidate) (string, bool) { return c.value + "\t" + c.help, true }

	switch shell {
	case shellZsh:
		line = zshLine
	case shellBash:
		var (
			quote    rune
			redirect bool
		)

		words, quote, redirect = splitBash(args[1])
		words = words[min(1, len(words)):] // without the program
		line = bashLine(words, args[2], quote)

		if redirect {
			words = nil
			found.files = true
		}
	}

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
// only the part that replaces typed, quoted like the rest of the word. Bash doesn't
// leave out the values that don't fit.
func bashLine(words []string, typed string, quote rune) func(candidate) (string, bool) {
	return func(c candidate) (string, bool) {
		word := words[len(words)-1]
		if !strings.HasPrefix(c.value, word) {
			return "", false
		}

		// Readline keeps what comes before typed, such as "--site=".
		head, ok := strings.CutSuffix(word, unquoteBash(typed, quote))
		if !ok {
			head = ""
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
		return strings.ReplaceAll(text, "'", `'\''`)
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

// quoteOpens is what scanBash reports when a quote opens, which begins a word even
// if nothing follows.
const quoteOpens = -1

// scanBash reads text as bash does, without expanding anything. It calls char for
// each character that is left without the quotes. plain is false for one that has no
// special meaning, because it was quoted. quote is the quote that text starts in, and
// the result the one that is still open at its end, or 0.
func scanBash(text string, quote rune, char func(r rune, plain bool)) rune {
	escaped := false

	for _, r := range text {
		switch {
		case escaped:
			if quote == '"' && !strings.ContainsRune(bashSpecialQuoted, r) {
				char('\\', false) // an ordinary character there
			}

			char(r, false)

			escaped = false
		case r == '\\' && quote != '\'':
			escaped = true

			char(quoteOpens, false)
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			char(r, false)
		case r == '\'' || r == '"':
			quote = r

			char(quoteOpens, false)
		default:
			char(r, true)
		}
	}

	return quote
}

func unquoteBash(text string, quote rune) string {
	var plain strings.Builder

	scanBash(text, quote, func(r rune, _ bool) {
		if r != quoteOpens {
			plain.WriteRune(r)
		}
	})

	return plain.String()
}

// splitBash splits a line into words and leaves out redirections. The last word may
// be unfinished or empty. The second result is the quote that is still open, or 0.
// The third reports whether the line ends in the file of a redirection.
func splitBash(line string) ([]string, rune, bool) {
	var (
		words    []string
		word     strings.Builder
		inside   bool // a word has begun
		target   bool // the word is the file of a redirection
		operator bool // the last character was part of one, such as ">"
	)

	end := func() {
		if inside && !target {
			words = append(words, word.String())
		}

		target = target && !inside
		inside = false

		word.Reset()
	}

	quote := scanBash(line, 0, func(r rune, plain bool) {
		switch {
		case r == quoteOpens:
			inside, operator = true, false
		case plain && operator && strings.ContainsRune("<>&|", r):
		case plain && strings.ContainsRune("<>", r):
			// What stands right before it, as in "2>", belongs to it.
			if before := word.String(); before == "&" || strings.Trim(before, digits) == "" {
				inside = false
			}

			end()

			target, operator = true, true
		case plain && strings.ContainsRune(" \t\n", r):
			end()

			operator = false
		default:
			word.WriteRune(r)

			inside, operator = true, false
		}
	})

	if target {
		return words, quote, true
	}

	return append(words, word.String()), quote, false
}
