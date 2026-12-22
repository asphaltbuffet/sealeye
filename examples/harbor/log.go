package main

import (
	"context"
	"fmt"
	"io"

	"github.com/asphaltbuffet/sealeye"
)

const (
	mostSeals = 500
	manySeals = 50
)

type logInput struct {
	Logbook

	Species string
	Count   int
	Site    string
	Yes     bool
	Pick    bool
}

type logResult struct {
	Logged  bool   `json:"logged"`
	Species string `json:"species"`
	Site    string `json:"site"`
	Count   int    `json:"count"`
}

func (r logResult) WriteText(w io.Writer) error {
	if !r.Logged {
		_, err := fmt.Fprintln(w, "nothing logged")

		return err
	}

	seals := "seals"
	if r.Count == 1 {
		seals = "seal"
	}

	_, err := fmt.Fprintf(w, "logged %d %s %s at %s\n", r.Count, r.Species, seals, r.Site)

	return err
}

func newLog() *sealeye.Command[logInput, logResult] {
	return &sealeye.Command[logInput, logResult]{
		Name:     "log",
		Short:    "pretend to log a sighting",
		Examples: []string{"log grey 12 --site sandbar", "log harbor 80 --yes", "log ringed 2 --pick"},
		Input: func(b *sealeye.Binder, in *logInput) {
			in.Site = "north-pier"
			b.Form(
				sealeye.Arg(&in.Species, "species", sealeye.OneOf(allSpecies()...)).Help("what you saw"),
				sealeye.Arg(&in.Count, "count", sealeye.Range(1, mostSeals)).Help("how many you saw"),
			)
			b.Flag(&in.Site, "site", "", "where you saw them", sealeye.OneOf(allSites()...))
			b.Flag(&in.Yes, "yes", "y", "don't ask about large counts")
			b.Flag(&in.Pick, "pick", "", "choose the site from a list")
		},
		Run: logSighting,
	}
}

func logSighting(ctx context.Context, io *sealeye.IO, in logInput) (logResult, error) {
	if in.Pick {
		site, err := io.Choose(ctx, "Which site?", allSites(), "site")
		if err != nil {
			return logResult{}, err
		}

		in.Site = site
	}

	result := logResult{Logged: true, Species: in.Species, Site: in.Site, Count: in.Count}

	if in.Count <= manySeals {
		return result, nil
	}

	io.Warn("%d is a lot of seals for one sighting", in.Count)

	if in.Yes {
		return result, nil
	}

	ok, err := io.Confirm(ctx, fmt.Sprintf("Log %d seals?", in.Count), "yes")
	if err != nil {
		return logResult{}, err
	}

	if !ok {
		result.Logged = false

		// The result already says what happened, so only set the exit code.
		return result, sealeye.Exit(1)
	}

	return result, nil
}
