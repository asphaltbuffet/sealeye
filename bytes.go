package sealeye

import (
	"errors"
	"math/big"
	"slices"
	"strconv"
	"strings"
)

// Bytes is a size that counts bytes. A flag or argument of this type reads
// text such as 512B, 10MB and 3KiB. KB, MB, GB and TB are powers of 1000, and
// KiB, MiB, GiB and TiB are powers of 1024. Case doesn't matter.
//
// The B is required, because tools disagree about what 10M means. A fraction
// such as 1.5GB is fine if it comes to a whole number of bytes.
//
// Help and messages print a size in the largest unit that holds it without
// rounding, so a default of 10,000,000 shows as 10MB and reads back the same.
type Bytes int64

const sizeHint = "is not a size (try 512B, 10MB or 3KiB)"

var (
	errSize     = errors.New(sizeHint)
	errNegative = errors.New("must not be negative")
	errFraction = errors.New("is not a whole number of bytes")
	errTooLarge = errors.New("is too large")
)

// sizeUnit is one unit of size. The table runs from the largest unit to the
// smallest, which is the order that [Bytes.String] tries them in.
type sizeUnit struct {
	name string
	size int64
}

var sizeUnits = []sizeUnit{
	{"TiB", 1 << 40}, {"TB", 1_000_000_000_000},
	{"GiB", 1 << 30}, {"GB", 1_000_000_000},
	{"MiB", 1 << 20}, {"MB", 1_000_000},
	{"KiB", 1 << 10}, {"KB", 1_000},
	{"B", 1},
}

// parseBytes reads a size such as 10MB. Its errors read as the end of a
// sentence about the text.
func parseBytes(text string) (Bytes, error) {
	text = strings.TrimSpace(text)

	negative := strings.HasPrefix(text, "-")
	text = strings.TrimPrefix(text, "-")

	end := strings.IndexFunc(text, func(r rune) bool { return r != '.' && (r < '0' || r > '9') })
	if end < 0 {
		end = len(text)
	}

	number, unit := text[:end], text[end:]

	// Only plain decimals pass, never the exponents and fractions that
	// [big.Rat] would also read.
	if number == "" || strings.Count(number, ".") > 1 || number == "." {
		return 0, errSize
	}

	if unit == "" {
		return 0, errors.New("needs a unit: did you mean " + number + "B?")
	}

	if len(unit) == 1 && strings.ContainsAny(unit, "kKmMgGtT") {
		u := strings.ToUpper(unit)

		return 0, errors.New("is ambiguous: did you mean " + number + u + "B or " + number + u + "iB?")
	}

	i := slices.IndexFunc(sizeUnits, func(u sizeUnit) bool { return strings.EqualFold(u.name, unit) })
	if i < 0 {
		return 0, errSize
	}

	if negative {
		return 0, errNegative
	}

	count, ok := new(big.Rat).SetString(number)
	if !ok {
		return 0, errSize
	}

	count.Mul(count, new(big.Rat).SetInt64(sizeUnits[i].size))

	if !count.IsInt() {
		return 0, errFraction
	}

	if !count.Num().IsInt64() {
		return 0, errTooLarge
	}

	return Bytes(count.Num().Int64()), nil
}

// String writes the size in the largest unit that holds it exactly, so that
// the text reads back as the same size.
func (b Bytes) String() string {
	n := int64(b)
	if n == 0 {
		return "0B"
	}

	for _, u := range sizeUnits {
		if n%u.size == 0 {
			return strconv.FormatInt(n/u.size, 10) + u.name
		}
	}

	return strconv.FormatInt(n, 10) + "B" // unreachable: the B unit divides everything
}
