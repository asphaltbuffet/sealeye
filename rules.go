package sealeye

import (
	"cmp"
	"errors"
	"fmt"
	"reflect"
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
			return fmt.Errorf("must be at least %s", show(lo))
		}

		return nil
	})
}

// Max accepts values of hi or less.
func Max[T cmp.Ordered](hi T) Rule[T] {
	return Check(func(v T) error {
		if v > hi {
			return fmt.Errorf("must be at most %s", show(hi))
		}

		return nil
	})
}

// Range accepts values from lo to hi, including both.
func Range[T cmp.Ordered](lo, hi T) Rule[T] {
	return Check(func(v T) error {
		if v < lo || v > hi {
			return fmt.Errorf("must be between %s and %s", show(lo), show(hi))
		}

		return nil
	})
}

// OneOf accepts only the listed values. Help shows them as choices.
func OneOf[T comparable](values ...T) Rule[T] {
	choices := make([]string, len(values))
	for i, v := range values {
		choices[i] = show(v)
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

// Each applies rules to every value of a list, for a flag that can be repeated.
// [Args] does this by itself.
func Each[T any](rules ...Rule[T]) Rule[[]T] {
	each := Check(func(values []T) error {
		for i, v := range values {
			if err := checkAll(rules, v); err != nil {
				return &valueError{text: formatValue(reflect.ValueOf(values).Index(i)), err: err}
			}
		}

		return nil
	})
	each.choices = allChoices(rules)

	return each
}

// IfSet applies rules to the value of a pointer, unless the pointer is nil.
func IfSet[T any](rules ...Rule[T]) Rule[*T] {
	set := Check(func(v *T) error {
		if v == nil {
			return nil
		}

		return checkAll(rules, *v)
	})
	set.choices = allChoices(rules)

	return set
}

func checkAll[T any](rules []Rule[T], v T) error {
	for _, rule := range rules {
		if err := rule.check(v); err != nil {
			return err
		}
	}

	return nil
}

func allChoices[T any](rules []Rule[T]) []string {
	var choices []string
	for _, rule := range rules {
		choices = append(choices, rule.choices...)
	}

	return choices
}

// show writes a value the way help does, so that messages and help agree.
func show[T any](v T) string { return formatValue(reflect.ValueOf(v)) }
