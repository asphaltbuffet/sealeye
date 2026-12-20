package sealeye_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/asphaltbuffet/sealeye"
)

func resolve[In any](t *testing.T, app *sealeye.App, inv sealeye.Invocation) (In, error) {
	t.Helper()

	for _, err := range app.Check() {
		t.Fatal(err)
	}

	v, err := app.Resolve(t.Context(), inv)
	if err != nil {
		var zero In

		return zero, err
	}

	in, ok := v.(In)
	if !ok {
		t.Fatalf("resolved %T", v)
	}

	return in, nil
}

func args(line string) sealeye.Invocation {
	return sealeye.Invocation{Args: strings.Fields(line)}
}

func wantProblems(t *testing.T, err error, want ...string) {
	t.Helper()

	var usage *sealeye.UsageError
	if !errors.As(err, &usage) {
		t.Fatalf("got %v, want a usage error", err)
	}

	if !slices.Equal(usage.Problems, want) {
		t.Errorf("\n got %q\nwant %q", usage.Problems, want)
	}
}

type syntaxInput struct {
	Lang    string
	Force   bool
	Verbose int
	Num     int
	Rest    []string
}

func syntaxApp() *sealeye.App {
	return oneCommand(func(b *sealeye.Binder, in *syntaxInput) {
		in.Lang = "default"
		b.Form(sealeye.Args(&in.Rest, "rest").Optional())
		b.Flag(&in.Lang, "lang", "l", "")
		b.Flag(&in.Force, "force-input", "I", "")
		b.Flag(&in.Num, "num", "n", "")
		b.Count(&in.Verbose, "verbose", "v", "")
	})
}

func TestSyntax(t *testing.T) {
	t.Parallel()

	tests := map[string]syntaxInput{
		"":                         {Lang: "default"},
		"--lang go":                {Lang: "go"},
		"--lang=go":                {Lang: "go"},
		"-l go":                    {Lang: "go"},
		"-lgo":                     {Lang: "go"},
		"-l=go":                    {Lang: "go"},
		"-Il go":                   {Lang: "go", Force: true},
		"-Ilgo":                    {Lang: "go", Force: true},
		"--force-input":            {Lang: "default", Force: true},
		"--force-input=false":      {Lang: "default"},
		"-I=false":                 {Lang: "default"},
		"a --lang go b":            {Lang: "go", Rest: []string{"a", "b"}},
		"-- -x --lang":             {Lang: "default", Rest: []string{"-x", "--lang"}},
		"--lang=":                  {Lang: ""},
		"--lang a --lang b":        {Lang: "b"},
		"-vvv":                     {Lang: "default", Verbose: 3},
		"-v --verbose":             {Lang: "default", Verbose: 2},
		"--verbose=4 -v":           {Lang: "default", Verbose: 5},
		"-5":                       {Lang: "default", Rest: []string{"-5"}},
		"-.5":                      {Lang: "default", Rest: []string{"-.5"}},
		"-":                        {Lang: "default", Rest: []string{"-"}},
		"--num -5":                 {Lang: "default", Num: -5},
		"-n-5":                     {Lang: "default", Num: -5},
		"--lang -x":                {Lang: "-x"},
		"--lang=--force-input":     {Lang: "--force-input"},
		"--force-input yes --json": {Lang: "default", Force: true, Rest: []string{"yes"}},
	}

	for line, want := range tests {
		t.Run(line, func(t *testing.T) {
			t.Parallel()

			got, err := resolve[syntaxInput](t, syntaxApp(), args("do "+line))
			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(got, want) {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestDigitFlagIsNotAnArgument(t *testing.T) {
	t.Parallel()

	app := oneCommand(func(b *sealeye.Binder, in *struct{ Five bool }) { b.Flag(&in.Five, "five", "5", "") })

	got, err := resolve[struct{ Five bool }](t, app, args("do -5"))
	if err != nil || !got.Five {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestShapeIsChosenByArgumentCount(t *testing.T) {
	t.Parallel()

	tests := map[string]aocInput{
		"add aoc https://x":            {URL: "https://x"},
		"add aoc 2015 1":               {Year: 2015, Day: 1},
		"add aoc 2015 1 --lang go":     {Year: 2015, Day: 1, Language: "go"},
		"--quiet add aoc 2015 1":       {Year: 2015, Day: 1},
		"add -q --plain aoc 2015 -- 1": {Year: 2015, Day: 1},
	}

	for line, want := range tests {
		t.Run(line, func(t *testing.T) {
			t.Parallel()

			got, err := resolve[aocInput](t, newTestApp(), args(line))
			if err != nil || got != want {
				t.Errorf("got %+v, %v, want %+v", got, err, want)
			}
		})
	}
}

func TestRouting(t *testing.T) {
	t.Parallel()

	one := func(name string, aliases ...string) *sealeye.Command[[]string, string] {
		return &sealeye.Command[[]string, string]{
			Name: name, Aliases: aliases,
			Input: func(b *sealeye.Binder, in *[]string) {
				*in = []string{name}
				b.Form(sealeye.Args(in, "rest").Optional())
			},
			Run: nil,
		}
	}

	app := &sealeye.App{Name: "demo", Root: one("root"), Commands: sealeye.Commands{one("sync", "s")}}

	tests := map[string][]string{
		"":          {"root"},
		"x":         {"x"},
		"sync":      {"sync"},
		"s":         {"sync"},
		"s a b":     {"a", "b"},
		"-q s a":    {"a"},
		"x sync":    {"x", "sync"},
		"-- sync":   {"sync"},
		"-- -q":     {"-q"},
		"--quiet x": {"x"},
	}

	for line, want := range tests {
		t.Run(line, func(t *testing.T) {
			t.Parallel()

			got, err := app.Resolve(t.Context(), args(line))
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("got %v, %v, want %v", got, err, want)
			}
		})
	}
}

func TestProblems(t *testing.T) {
	t.Parallel()

	dirApp := oneCommand(func(b *sealeye.Binder, in *values) { b.Form(sealeye.Arg(&in.A, "dir")) })
	pairApp := oneCommand(func(b *sealeye.Binder, in *struct{ A, B bool }) {
		b.Flag(&in.A, "a", "", "")
		b.Flag(&in.B, "b", "", "")
		b.Exclusive("a", "b")
	})
	requiredApp := oneCommand(func(b *sealeye.Binder, in *values) { b.Flag(&in.A, "identity", "", "").Required() })
	listApp := oneCommand(func(b *sealeye.Binder, in *struct{ N []int }) { b.Flag(&in.N, "n", "", "") })

	tests := []struct {
		app  *sealeye.App
		line string
		want []string
	}{
		{newTestApp(), "add aoc 2014 26", []string{
			"<year> 2014 must be at least 2015", "<day> 26 must be between 1 and 25",
		}},
		{newTestApp(), "add aoc twenty 1", []string{`<year> "twenty" is not a whole number`}},
		{newTestApp(), "add aoc", []string{"expected <url> or <year> <day>, got 0 arguments"}},
		{newTestApp(), "add aoc u 1 2", []string{"expected <url> or <year> <day>, got 3 arguments"}},
		{dirApp, "do", []string{"missing argument <dir>"}},
		{dirApp, "do a b", []string{`unexpected argument "b"`}},
		{requiredApp, "do a --identity x", []string{`unexpected argument "a"`}},
		{newTestApp(), "add aoc u --lnag go", []string{"unknown flag --lnag (did you mean --lang?)"}},
		{newTestApp(), "add aoc u --zzzzzz", []string{"unknown flag --zzzzzz"}},
		{newTestApp(), "add aoc u -Iz", []string{"unknown flag -z"}},
		{newTestApp(), "add aoc u --lang --json", []string{"--lang needs a value"}},
		{newTestApp(), "add aoc u --lang", []string{"--lang needs a value"}},
		{newTestApp(), "add aoc u -l -I", []string{"--lang needs a value"}},
		{newTestApp(), "add aoc u --force-input=maybe", []string{`--force-input "maybe" is not true or false`}},
		{newTestApp(), "add aoc u --quiet=loud", []string{`--quiet "loud" must be 0, 1, 2, true or false`}},
		{listApp, "do --n 1 --n x", []string{`--n "x" is not a whole number`}},
		{pairApp, "do --a --b", []string{"--a and --b cannot be used together"}},
		{requiredApp, "do", []string{"--identity is required"}},
		{requiredApp, "do --identity", []string{"--identity needs a value"}},
		{newTestApp(), "ad", []string{`unknown command "ad" for "demo" (did you mean "add"?)`}},
		{newTestApp(), "add zzzzzz", []string{`unknown command "zzzzzz" for "demo add"`}},
		{newTestApp(), "add", []string{"demo add needs a command"}},
		{newTestApp(), "--lang go add aoc 2015 1", []string{"put --lang after the command name"}},
		{newTestApp(), "-l go add aoc 2015 1", []string{"put -l after the command name"}},
		{newTestApp(), "--nope add aoc 2015 1", []string{"unknown flag --nope"}},
	}

	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			t.Parallel()

			_, err := tt.app.Resolve(t.Context(), args(tt.line))
			wantProblems(t, err, tt.want...)
		})
	}
}

func TestDefaultsAreNotShared(t *testing.T) {
	t.Parallel()

	type tagInput struct{ Tags []string }

	defaults := []string{"a"}
	app := oneCommand(func(b *sealeye.Binder, in *tagInput) {
		in.Tags = defaults
		b.Flag(&in.Tags, "tag", "", "")
	})

	for _, tt := range []struct {
		line string
		want []string
	}{
		{"do --tag b --tag c", []string{"b", "c"}},
		{"do --tag b", []string{"b"}},
		{"do", []string{"a"}},
	} {
		got, err := resolve[tagInput](t, app, args(tt.line))
		if err != nil || !slices.Equal(got.Tags, tt.want) {
			t.Errorf("%s: got %v, %v, want %v", tt.line, got.Tags, err, tt.want)
		}
	}
}

func TestValidateRunsLast(t *testing.T) {
	t.Parallel()

	calls := 0
	cmd := newAoC()
	cmd.Validate = func(in *aocInput) error {
		calls++

		if in.Day == 13 {
			return errors.New("day 13 is unlucky")
		}

		in.Language = "from validate"

		return nil
	}
	app := appOf(cmd)

	got, err := resolve[aocInput](t, app, args("aoc 2015 2"))
	if want := (aocInput{Year: 2015, Day: 2, Language: "from validate"}); err != nil || got != want {
		t.Errorf("got %+v, %v", got, err)
	}

	_, err = app.Resolve(t.Context(), args("aoc 2015 13"))
	wantProblems(t, err, "day 13 is unlucky")

	_, err = app.Resolve(t.Context(), args("aoc 2014 13"))
	wantProblems(t, err, "<year> 2014 must be at least 2015")

	if calls != 2 {
		t.Errorf("Validate ran %d times, want 2", calls)
	}
}

func TestUsageError(t *testing.T) {
	t.Parallel()

	if got := (&sealeye.UsageError{Problems: []string{"a", "b"}}).Error(); got != "a; b" {
		t.Errorf("got %q", got)
	}

	wantProblems(t, sealeye.Usagef("bad %d", 1), "bad 1")
}

func FuzzResolve(f *testing.F) {
	for _, seed := range []string{"add aoc 2015 1 --lang go", "-Il go -- -x", "-vvv --lang= =", "--=x -", "help add", "-é"} {
		f.Add(seed)
	}

	app := newTestApp()
	app.Root = doCommand(func(b *sealeye.Binder, in *syntaxInput) {
		b.Form(sealeye.Args(&in.Rest, "rest").Optional())
		b.Flag(&in.Lang, "word", "w", "")
		b.Count(&in.Verbose, "verbose", "v", "")
	})

	f.Fuzz(func(t *testing.T, line string) {
		if v, err := app.Resolve(
			t.Context(),
			sealeye.Invocation{Args: strings.Split(line, " ")},
		); v == nil &&
			err == nil {
			t.Error("no input and no error")
		}
	})
}
