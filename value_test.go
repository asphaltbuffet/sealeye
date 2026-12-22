package sealeye

import (
	"net/netip"
	"reflect"
	"testing"
	"time"
)

type language string

func TestSetValue(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		texts []string
		want  any
	}{
		"string":       {[]string{"a b"}, "a b"},
		"named string": {[]string{"go"}, language("go")},
		"bool":         {[]string{"true"}, true},
		"int":          {[]string{"-5"}, -5},
		"uint8":        {[]string{"255"}, uint8(255)},
		"float64":      {[]string{"1.5"}, 1.5},
		"duration":     {[]string{"1m30s"}, 90 * time.Second},
		"unmarshaler":  {[]string{"10.0.0.1"}, netip.MustParseAddr("10.0.0.1")},
		"pointer":      {[]string{"30s"}, new(30 * time.Second)},
		"slice":        {[]string{"1", "2"}, []int{1, 2}},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			typ := reflect.TypeOf(tt.want)
			if !supported(typ) {
				t.Fatalf("%v is not supported", typ)
			}

			dst := reflect.New(typ).Elem()
			if err := setValue(dst, tt.texts, conv{}); err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(dst.Interface(), tt.want) {
				t.Errorf("got %v, want %v", dst.Interface(), tt.want)
			}
		})
	}
}

func TestSetValueErrors(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		dst  any
		text string
		want string
	}{
		"text into int":       {new(int), "abc", "is not a whole number"},
		"large uint8":         {new(uint8), "300", "is out of range"},
		"negative uint8":      {new(uint8), "-1", "is out of range"},
		"text into float":     {new(float64), "abc", "is not a number"},
		"number for duration": {new(time.Duration), "5", "is not a duration (try 30s, 5m, 2d or 1w)"},
		"text into bool":      {new(bool), "maybe", "is not true or false"},
		"inside a slice":      {new([]int), "x", "is not a whole number"},
		"unsupported type":    {new(chan int), "x", "has unsupported type chan int"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := setValue(reflect.ValueOf(tt.dst).Elem(), []string{tt.text}, conv{})
			if err == nil || err.Error() != tt.want {
				t.Errorf("got %v, want %q", err, tt.want)
			}
		})
	}
}

func TestSetValueDoesNotWriteThroughDefaults(t *testing.T) {
	t.Parallel()

	list := []int{1, 2}
	number := 1
	listField, numberField := list, &number

	if err := setValue(reflect.ValueOf(&listField).Elem(), []string{"9", "9"}, conv{}); err != nil {
		t.Fatal(err)
	}

	if err := setValue(reflect.ValueOf(&numberField).Elem(), []string{"9"}, conv{}); err != nil {
		t.Fatal(err)
	}

	if list[0] != 1 || number != 1 {
		t.Errorf("defaults changed: %v %d", list, number)
	}
}

func TestUnsupportedTypes(t *testing.T) {
	t.Parallel()

	for _, v := range []any{map[string]string{}, make(chan int), struct{}{}, [][]int{}, new(*int)} {
		if supported(reflect.TypeOf(v)) {
			t.Errorf("%T should not be supported", v)
		}
	}
}
