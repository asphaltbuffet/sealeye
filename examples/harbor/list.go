package main

import (
	"context"
	"io"
	"slices"
	"strconv"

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

	paint := sealeye.Paint(w)
	table := sealeye.NewTable(w, "DATE", "SITE", "SPECIES", "COUNT")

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
