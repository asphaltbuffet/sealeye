package sealeye

import "testing"

func TestDidYouMean(t *testing.T) {
	t.Parallel()

	quote := func(name string) string { return `"` + name + `"` }

	for name, tt := range map[string]struct {
		word  string
		names []string
		want  string
	}{
		"nothing close":              {"zzzzzz", []string{"verbose", "list"}, ""},
		"a typing mistake":           {"lnag", []string{"lang", "list"}, ` (did you mean "lang"?)`},
		"the start of a name":        {"verb", []string{"verbose", "list"}, ` (did you mean "verbose"?)`},
		"two names, shorter first":   {"verb", []string{"verbatim", "verbose"}, ` (did you mean "verbose" or "verbatim"?)`},
		"three names":                {"ver", []string{"verb", "versus", "verse"}, ` (did you mean "verb", "verse" or "versus"?)`},
		"at most three, same choice": {"v", []string{"vz", "vy", "vxx", "vaa", "vbb"}, ` (did you mean "vy", "vz" or "vaa"?)`},
		"the order of names is moot": {"v", []string{"vbb", "vaa", "vxx", "vz", "vy"}, ` (did you mean "vy", "vz" or "vaa"?)`},
		"a close name comes first":   {"verbos", []string{"verbosity", "verbose"}, ` (did you mean "verbose" or "verbosity"?)`},
		"a close name that starts":   {"ad", []string{"add"}, ` (did you mean "add"?)`},
		"names twice":                {"ver", []string{"verb", "verb"}, ` (did you mean "verb"?)`},
		"an empty word":              {"", []string{"verb", "list"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := didYouMean(tt.word, tt.names, quote); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
