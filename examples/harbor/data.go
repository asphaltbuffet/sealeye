package main

import "time"

type sighting struct {
	Date    string `json:"date"`
	Site    string `json:"site"`
	Species string `json:"species"`
	Count   int    `json:"count"`
}

func allSpecies() []string { return []string{"grey", "harbor", "ringed"} }

func allSites() []string { return []string{"north-pier", "sandbar", "kelp-point", "fog-rock"} }

func allSightings() []sighting {
	return []sighting{
		{Date: "2026-05-02", Site: "north-pier", Species: "grey", Count: 14},
		{Date: "2026-05-02", Site: "sandbar", Species: "harbor", Count: 22},
		{Date: "2026-05-03", Site: "kelp-point", Species: "grey", Count: 31},
		{Date: "2026-05-03", Site: "sandbar", Species: "ringed", Count: 3},
		{Date: "2026-05-04", Site: "fog-rock", Species: "harbor", Count: 8},
	}
}

// camp is what a survey finds at one site.
type camp struct {
	site     string
	photos   int           // 0 if nobody knows how many there are
	perPhoto time.Duration // how long it takes to count the seals in one
	seals    int
	fog      time.Duration // how long it takes to give up; 0 for a clear day
}

func camps() []camp {
	return []camp{
		{site: "north-pier", photos: 24, perPhoto: 100 * time.Millisecond, seals: 14},
		{site: "sandbar", photos: 40, perPhoto: 90 * time.Millisecond, seals: 25},
		{site: "kelp-point", photos: 30, perPhoto: 150 * time.Millisecond, seals: 31},
		{site: "fog-rock", fog: 2 * time.Second},
	}
}
