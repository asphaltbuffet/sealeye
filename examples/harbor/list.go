package main

import (
	"context"
	"fmt"
	"io"
	"slices"
	"text/tabwriter"

	"github.com/asphaltbuffet/sealeye"
)

type listInput struct {
	Species string
	Sites   []string
	Min     int
}

type sightingList struct {
	Sightings []sighting `json:"sightings"`
}

func (l sightingList) WriteText(w io.Writer) error {
	if len(l.Sightings) == 0 {
		return nil
	}

	const gap = 2

	table := tabwriter.NewWriter(w, 0, 0, gap, ' ', 0)

	fmt.Fprintln(table, "DATE\tSITE\tSPECIES\tCOUNT")

	for _, s := range l.Sightings {
		fmt.Fprintf(table, "%s\t%s\t%s\t%d\n", s.Date, s.Site, s.Species, s.Count)
	}

	return table.Flush()
}

func newList() *sealeye.Command[listInput, sightingList] {
	return &sealeye.Command[listInput, sightingList]{
		Name:     "list",
		Aliases:  []string{"ls"},
		Short:    "list past sightings",
		Examples: []string{"list --species grey", "list --site sandbar --site fog-rock --json"},
		Input: func(b *sealeye.Binder, in *listInput) {
			in.Min = 1
			b.Flag(&in.Species, "species", "s", "only this species", sealeye.OneOf(allSpecies()...)).
				Env("HARBOR_SPECIES").
				Config("list.species")
			b.Flag(&in.Sites, "site", "", "only this site; can be repeated", sealeye.Each(sealeye.OneOf(allSites()...)))
			b.Flag(&in.Min, "min", "m", "only sightings of at least this many seals", sealeye.Min(1))
		},
		Run: list,
	}
}

func list(_ context.Context, io *sealeye.IO, in listInput) (sightingList, error) {
	found := []sighting{} // not nil, so that --json prints [] when nothing matches

	for _, s := range allSightings() {
		if (in.Species == "" || s.Species == in.Species) &&
			(len(in.Sites) == 0 || slices.Contains(in.Sites, s.Site)) &&
			s.Count >= in.Min {
			found = append(found, s)
		}
	}

	if len(found) == 0 {
		io.Status("no sightings match")
	}

	return sightingList{Sightings: found}, nil
}
