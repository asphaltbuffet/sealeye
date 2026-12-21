package main

import "github.com/asphaltbuffet/sealeye"

// Logbook is the input that list and log share: where the sightings are kept.
type Logbook struct {
	Path string
}

func shareLogbook() *sealeye.SharedFlags {
	return sealeye.Share(func(b *sealeye.Binder, in *Logbook) {
		in.Path = "harbor.log"
		b.Flag(&in.Path, "logbook", "", "the file of sightings").
			Env("HARBOR_LOGBOOK").
			Config("logbook").
			Files()
	})
}

// sightings pretends to read the logbook. Its sightings are invented.
func (Logbook) sightings() []sighting { return allSightings() }
