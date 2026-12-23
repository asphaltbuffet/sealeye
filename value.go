package sealeye

import (
	"encoding"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
)

var errNotWhole = errors.New("is not a whole number")

// valueError records which of several texts could not be converted.
type valueError struct {
	text string
	err  error
}

func (e *valueError) Error() string { return e.err.Error() }
func (e *valueError) Unwrap() error { return e.err }

// supported reports whether [setValue] can fill a value of type t.
func supported(t reflect.Type) bool {
	if scalar(t) {
		return true
	}

	if isMap(t) {
		return scalar(t.Elem()) && !namesFile(t.Elem())
	}

	return (t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice) && scalar(t.Elem())
}

func scalar(t reflect.Type) bool {
	if unmarshals(t) {
		return true
	}

	switch t.Kind() { //nolint:exhaustive // every other kind is unsupported
	case reflect.String, reflect.Bool, reflect.Float32, reflect.Float64,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return true
	default:
		return false
	}
}

// unmarshals reports whether t is a non-pointer type that parses its own text.
func unmarshals(t reflect.Type) bool {
	return t.Kind() != reflect.Pointer && t.Kind() != reflect.Interface &&
		reflect.PointerTo(t).Implements(reflect.TypeFor[encoding.TextUnmarshaler]())
}

// isList reports whether a value of type t is filled from several texts.
func isList(t reflect.Type) bool {
	return t.Kind() == reflect.Slice && !unmarshals(t)
}

// isMap reports whether a value of type t is a map from strings, filled from
// several key=value texts.
func isMap(t reflect.Type) bool {
	return t.Kind() == reflect.Map && t.Key().Kind() == reflect.String && !unmarshals(t)
}

// repeats reports whether a flag of type t can be used again to add to its value.
func repeats(t reflect.Type) bool { return isList(t) || isMap(t) }

// setValue converts texts and stores the result in dst. texts holds one entry
// unless dst is a list. Pointers and lists get new storage, so a default that
// shares memory with the definition is never written to.
func setValue(dst reflect.Value, texts []string, c conv) error {
	t := dst.Type()

	switch {
	case !supported(t):
		return fmt.Errorf("has unsupported type %v", t)
	case isMap(t):
		return setMap(dst, texts, c)
	case isList(t):
		list := reflect.MakeSlice(t, len(texts), len(texts))
		for i, text := range texts {
			if err := setScalar(list.Index(i), text, c); err != nil {
				return &valueError{text: text, err: err}
			}
		}

		dst.Set(list)

		return nil
	case len(texts) != 1:
		return errors.New("needs exactly one value")
	}

	target := dst
	if t.Kind() == reflect.Pointer {
		target = reflect.New(t.Elem()).Elem()
	}

	if err := setScalar(target, texts[0], c); err != nil {
		return &valueError{text: texts[0], err: err}
	}

	if t.Kind() == reflect.Pointer {
		dst.Set(target.Addr())
	}

	return nil
}

func setScalar(dst reflect.Value, text string, c conv) error {
	if dst.Type() == reflect.TypeFor[time.Time]() {
		t, err := readTime(text, c)
		if err != nil {
			return err
		}

		dst.Set(reflect.ValueOf(t))

		return nil
	}

	if u, ok := reflect.TypeAssert[encoding.TextUnmarshaler](dst.Addr()); ok {
		return u.UnmarshalText([]byte(text))
	}

	if ok, err := setMeasure(dst, text); ok {
		return err
	}

	switch {
	case dst.Kind() == reflect.String:
		dst.SetString(text)
	case dst.Kind() == reflect.Bool:
		v, err := strconv.ParseBool(text)
		if err != nil {
			return errors.New("is not true or false")
		}

		dst.SetBool(v)
	case dst.CanInt():
		v, err := strconv.ParseInt(text, 10, dst.Type().Bits())
		if err != nil {
			return numberError(err, errNotWhole)
		}

		dst.SetInt(v)
	case dst.CanUint():
		v, err := strconv.ParseUint(text, 10, dst.Type().Bits())
		if err != nil {
			if _, signedErr := strconv.ParseInt(text, 10, 64); signedErr == nil {
				return numberError(strconv.ErrRange, errNotWhole)
			}

			return numberError(err, errNotWhole)
		}

		dst.SetUint(v)
	case dst.CanFloat():
		v, err := strconv.ParseFloat(text, dst.Type().Bits())
		if err != nil {
			return numberError(err, errors.New("is not a number"))
		}

		dst.SetFloat(v)
	}

	return nil
}

func numberError(err, syntax error) error {
	if errors.Is(err, strconv.ErrRange) {
		return errors.New("is out of range")
	}

	return syntax
}

// setMeasure fills a duration or a size, which are integers that read units.
// It reports whether dst is one of them.
func setMeasure(dst reflect.Value, text string) (bool, error) {
	var (
		n   int64
		err error
	)

	switch dst.Type() {
	case reflect.TypeFor[time.Duration]():
		var d time.Duration

		d, err = parseDuration(text)
		n = int64(d)
	case reflect.TypeFor[Bytes]():
		var b Bytes

		b, err = parseBytes(text)
		n = int64(b)
	default:
		return false, nil
	}

	if err != nil {
		return true, err
	}

	dst.SetInt(n)

	return true, nil
}

// setMap fills a map from texts of the form key=value. The value is split from
// the key at the first "=", so it may contain one.
func setMap(dst reflect.Value, texts []string, c conv) error {
	t := dst.Type()
	m := reflect.MakeMapWithSize(t, len(texts))

	for _, text := range texts {
		key, value, ok := strings.Cut(text, "=")

		switch {
		case !ok:
			return &valueError{text: text, err: errors.New("is not key=value")}
		case key == "":
			return &valueError{text: text, err: errors.New("has an empty key")}
		case m.MapIndex(reflect.ValueOf(key).Convert(t.Key())).IsValid():
			return &valueError{text: text, err: fmt.Errorf("repeats the key %q", key)}
		}

		elem := reflect.New(t.Elem()).Elem()
		if err := setScalar(elem, value, c); err != nil {
			return &valueError{text: text, err: err}
		}

		m.SetMapIndex(reflect.ValueOf(key).Convert(t.Key()), elem)
	}

	dst.Set(m)

	return nil
}
