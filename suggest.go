package sealeye

// maxDistance is how many typing mistakes a suggestion may correct.
const maxDistance = 2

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
