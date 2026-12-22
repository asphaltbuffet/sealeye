package main

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"time"

	"github.com/asphaltbuffet/sealeye"
)

type listInput struct {
	Logbook

	Species string
	Sites   []string
	Min     int
	Date    string
	Since   time.Time
	Header  bool
}

type sightingList struct {
	Sightings []sighting `json:"sightings"`
	header    bool       // print the column names; not part of the JSON
}

func (l sightingList) WriteText(w io.Writer) error {
	if len(l.Sightings) == 0 {
		return nil
	}

	paint := sealeye.Paint(w)
	var header []string
	if l.header {
		header = []string{"DATE", "SITE", "SPECIES", "COUNT"}
	}

	table := sealeye.NewTable(w, header...)

	for _, s := range l.Sightings {
		table.Row(
			paint(sealeye.RoleMuted, s.Date), paint(sealeye.RoleName, s.Site), s.Species, strconv.Itoa(s.Count),
		)
	}

	return table.Flush()
}

func newList() *sealeye.Command[listInput, sightingList] {
	return &sealeye.Command[listInput, sightingList]{
		Name:     "list",
		Aliases:  []string{"ls"},
		Short:    "list past sightings",
		Examples: []string{"list --species grey", "list --site sandbar --site fog-rock --json", "list --no-header"},
		Input: func(b *sealeye.Binder, in *listInput) {
			in.Min = 1
			b.Flag(&in.Species, "species", "s", "only this species", sealeye.OneOf(allSpecies()...)).
				Env("HARBOR_SPECIES").
				Config("list.species").
				Renamed("kind")
			b.Flag(&in.Sites, "site", "", "only this site; can be repeated", sealeye.Each(sealeye.OneOf(allSites()...)))
			b.Flag(&in.Min, "min", "m", "only sightings of at least this many seals", sealeye.Min(1)).Alias("at-least")
			b.Flag(&in.Date, "date", "", "only this day").
				Placeholder("DATE").
				Suggest(func(context.Context, *sealeye.IO) ([]sealeye.Suggestion, error) { return daysAt(in.Sites), nil })
			b.Flag(&in.Since, "since", "", "only this day and later, such as 2026-05-03 or yesterday")
			in.Header = true
			b.Flag(&in.Header, "header", "", "print the column names").Negatable()
		},
		Run: list,
	}
}

func list(_ context.Context, io *sealeye.IO, in listInput) (sightingList, error) {
	found := []sighting{} // not nil, so that --json prints [] when nothing matches

	for _, s := range in.sightings() {
		if (in.Species == "" || s.Species == in.Species) &&
			(len(in.Sites) == 0 || slices.Contains(in.Sites, s.Site)) &&
			s.Count >= in.Min && (in.Date == "" || s.Date == in.Date) &&
			(in.Since.IsZero() || s.Date >= in.Since.Format(time.DateOnly)) {
			found = append(found, s)
		}
	}

	if len(found) == 0 {
		io.Status("no sightings match")
	}

	return sightingList{Sightings: found, header: in.Header}, nil
}

// daysAt returns the days with a sighting at one of the sites, or at any site if
// none is given.
func daysAt(sites []string) []sealeye.Suggestion {
	var days []sealeye.Suggestion

	counts := map[string]int{}

	for _, s := range allSightings() {
		if len(sites) != 0 && !slices.Contains(sites, s.Site) {
			continue
		}

		if counts[s.Date]++; counts[s.Date] == 1 {
			days = append(days, sealeye.Suggestion{Value: s.Date})
		}
	}

	for i, d := range days {
		days[i].Help = fmt.Sprintf("%d sightings", counts[d.Value])

		if counts[d.Value] == 1 {
			days[i].Help = "1 sighting"
		}
	}

	return days
}
