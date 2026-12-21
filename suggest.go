package sealeye

import (
	"slices"
	"strings"
)

// maxDistance is how many typing mistakes a suggestion may correct.
const maxDistance = 2

// maxHints is how many names a hint lists.
const maxHints = 3

// didYouMean returns a hint for a name that doesn't exist, or "". It lists the name
// within a few typing mistakes of word first, then names that start with word, up to
// three in all. Names are shown as format makes them. The hint doesn't depend on the
// order of names.
func didYouMean(word string, names []string, format func(string) string) string {
	if word == "" {
		return ""
	}

	// Shorter names are closer to what was typed.
	sorted := slices.Clone(names)
	slices.SortFunc(sorted, func(a, b string) int {
		if c := len([]rune(a)) - len([]rune(b)); c != 0 {
			return c
		}

		return strings.Compare(a, b)
	})
	sorted = slices.Compact(sorted)

	var found []string

	if near := nearest(word, sorted); near != "" {
		found = append(found, near)
	}

	for _, name := range sorted {
		if len(found) < maxHints && strings.HasPrefix(name, word) && !slices.Contains(found, name) {
			found = append(found, name)
		}
	}

	shown := make([]string, len(found))
	for i, name := range found {
		shown[i] = format(name)
	}

	switch len(shown) {
	case 0:
		return ""
	case 1:
		return " (did you mean " + shown[0] + "?)"
	default:
		last := len(shown) - 1

		return " (did you mean " + strings.Join(shown[:last], ", ") + " or " + shown[last] + "?)"
	}
}

// nearest returns the candidate closest to word, or "" if none is close.
func nearest(word string, candidates []string) string {
	best, bestDistance := "", maxDistance+1

	for _, candidate := range candidates {
		// A change to every letter isn't a typing mistake.
		d := distance(word, candidate)
		if d < bestDistance && d < len([]rune(candidate)) {
			best, bestDistance = candidate, d
		}
	}

	return best
}

// distance is the number of single-letter edits that turn a into b.
func distance(a, b string) int {
	from, to := []rune(a), []rune(b)

	row := make([]int, len(to)+1)
	for j := range row {
		row[j] = j
	}

	for i, x := range from {
		diagonal := row[0]
		row[0] = i + 1

		for j, y := range to {
			change := diagonal
			if x != y {
				change++
			}

			diagonal = row[j+1]
			row[j+1] = min(change, row[j]+1, diagonal+1)
		}
	}

	return row[len(to)]
}
