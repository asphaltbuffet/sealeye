package sealeye

import (
	"math"
	"reflect"
	"testing"
)

func TestParseBytes(t *testing.T) {
	t.Parallel()

	tests := map[string]Bytes{
		"0B":     0,
		"512B":   512,
		"10MB":   10_000_000,
		"3KiB":   3072,
		"1kb":    1000,
		"1KIB":   1024,
		"2gB":    2_000_000_000,
		"1TiB":   1 << 40,
		"1TB":    1_000_000_000_000,
		"1.5GB":  1_500_000_000,
		"0.5KiB": 512,
		"1.0KB":  1000,
	}

	for text, want := range tests {
		t.Run(text, func(t *testing.T) {
			t.Parallel()

			got, err := parseBytes(text)
			if err != nil {
				t.Fatal(err)
			}

			if got != want {
				t.Errorf("got %d, want %d", got, want)
			}
		})
	}
}

func TestParseBytesErrors(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"10M":                  "is ambiguous: did you mean 10MB or 10MiB?",
		"10k":                  "is ambiguous: did you mean 10KB or 10KiB?",
		"2.5G":                 "is ambiguous: did you mean 2.5GB or 2.5GiB?",
		"10":                   "needs a unit: did you mean 10B?",
		"1.5":                  "needs a unit: did you mean 1.5B?",
		"":                     "is not a size (try 512B, 10MB or 3KiB)",
		"MB":                   "is not a size (try 512B, 10MB or 3KiB)",
		"abc":                  "is not a size (try 512B, 10MB or 3KiB)",
		"10XB":                 "is not a size (try 512B, 10MB or 3KiB)",
		"1e3B":                 "is not a size (try 512B, 10MB or 3KiB)",
		"1/2B":                 "is not a size (try 512B, 10MB or 3KiB)",
		"1.2.3B":               "is not a size (try 512B, 10MB or 3KiB)",
		"-1B":                  "must not be negative",
		"-5MB":                 "must not be negative",
		"0.5B":                 "is not a whole number of bytes",
		"1.0001KB":             "is not a whole number of bytes",
		"9223372036854775808B": "is too large",
		"99999999TiB":          "is too large",
	}

	for text, want := range tests {
		t.Run(text, func(t *testing.T) {
			t.Parallel()

			_, err := parseBytes(text)
			if err == nil || err.Error() != want {
				t.Errorf("got %v, want %q", err, want)
			}
		})
	}
}

func TestParseBytesLargest(t *testing.T) {
	t.Parallel()

	got, err := parseBytes("9223372036854775807B")
	if err != nil || got != math.MaxInt64 {
		t.Errorf("got %d, %v", got, err)
	}
}

func TestBytesString(t *testing.T) {
	t.Parallel()

	tests := map[Bytes]string{
		0:                 "0B",
		1:                 "1B",
		512:               "512B",
		1000:              "1KB",
		1024:              "1KiB",
		3072:              "3KiB",
		10_000_000:        "10MB",
		1_500_000_000:     "1500MB",
		1 << 30:           "1GiB",
		1_000_000_000_000: "1TB",
		1025:              "1025B",
		-2048:             "-2KiB",
		math.MaxInt64:     "9223372036854775807B",
	}

	for b, want := range tests {
		t.Run(want, func(t *testing.T) {
			t.Parallel()

			if got := b.String(); got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

func TestBytesRoundTrip(t *testing.T) {
	t.Parallel()

	for _, b := range []Bytes{0, 1, 999, 1000, 1023, 1024, 4096, 128_000, 1_024_000_000, 1<<40 + 1, math.MaxInt64} {
		got, err := parseBytes(b.String())
		if err != nil || got != b {
			t.Errorf("%d printed as %q and read as %d, %v", int64(b), b.String(), int64(got), err)
		}
	}
}

func TestBytesAsValue(t *testing.T) {
	t.Parallel()

	var size Bytes

	if err := setValue(reflect.ValueOf(&size).Elem(), []string{"10MB"}, conv{}); err != nil {
		t.Fatal(err)
	}

	if size != 10_000_000 {
		t.Errorf("got %d", size)
	}

	err := setValue(reflect.ValueOf(&size).Elem(), []string{"10M"}, conv{})
	if err == nil || err.Error() != "is ambiguous: did you mean 10MB or 10MiB?" {
		t.Errorf("got %v", err)
	}

	var sizes []Bytes

	if err = setValue(reflect.ValueOf(&sizes).Elem(), []string{"1KB", "1KiB"}, conv{}); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(sizes, []Bytes{1000, 1024}) {
		t.Errorf("got %v", sizes)
	}
}

func TestBytesTypeName(t *testing.T) {
	t.Parallel()

	for _, v := range []any{Bytes(0), new(Bytes), []Bytes{}} {
		want := "size"
		if _, list := v.([]Bytes); list {
			want = "sizes"
		}

		if got := typeName(reflect.TypeOf(v)); got != want {
			t.Errorf("%T: got %q, want %q", v, got, want)
		}
	}
}

func TestBytesRules(t *testing.T) {
	t.Parallel()

	if err := Min(Bytes(1024)).check(512); err == nil || err.Error() != "must be at least 1KiB" {
		t.Errorf("min: %v", err)
	}

	if err := Max(Bytes(10_000_000)).check(20_000_000); err == nil || err.Error() != "must be at most 10MB" {
		t.Errorf("max: %v", err)
	}

	if err := Range(Bytes(1000), Bytes(1<<20)).check(5); err == nil || err.Error() != "must be between 1KB and 1MiB" {
		t.Errorf("range: %v", err)
	}

	if err := Range(Bytes(1000), Bytes(1<<20)).check(5000); err != nil {
		t.Errorf("range in bounds: %v", err)
	}
}
