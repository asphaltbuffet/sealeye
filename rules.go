package sealeye

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Rule checks one value. Pass rules to [Binder.Flag], [Arg] or [Args].
//
// A rule's message reads as the end of a sentence about the value, such as
// "must be at least 1", because it is printed after the flag and its value.
type Rule[T any] struct {
	check   func(T) error
	choices []string
}

// Min accepts values of lo or more.
func Min[T cmp.Ordered](lo T) Rule[T] {
	return Check(func(v T) error {
		if v < lo {
			return fmt.Errorf("must be at least %v", lo)
		}

		return nil
	})
}

// Max accepts values of hi or less.
func Max[T cmp.Ordered](hi T) Rule[T] {
	return Check(func(v T) error {
		if v > hi {
			return fmt.Errorf("must be at most %v", hi)
		}

		return nil
	})
}

// Range accepts values from lo to hi, including both.
func Range[T cmp.Ordered](lo, hi T) Rule[T] {
	return Check(func(v T) error {
		if v < lo || v > hi {
			return fmt.Errorf("must be between %v and %v", lo, hi)
		}

		return nil
	})
}

// OneOf accepts only the listed values. Help shows them as choices.
func OneOf[T comparable](values ...T) Rule[T] {
	choices := make([]string, len(values))
	for i, v := range values {
		choices[i] = fmt.Sprint(v)
	}

	rule := Check(func(v T) error {
		if !slices.Contains(values, v) {
			return fmt.Errorf("must be one of: %s", strings.Join(choices, ", "))
		}

		return nil
	})
	rule.choices = choices

	return rule
}

// NotEmpty rejects an empty string.
func NotEmpty() Rule[string] {
	return Check(func(v string) error {
		if v == "" {
			return errors.New("must not be empty")
		}

		return nil
	})
}

// Check makes a rule from a function.
func Check[T any](fn func(T) error) Rule[T] {
	return Rule[T]{check: fn}
}
