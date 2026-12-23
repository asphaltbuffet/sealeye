package main

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/asphaltbuffet/sealeye"
)

const (
	chartCount   = 24
	oldChart     = 12
	findCharts   = 1500 * time.Millisecond
	fetchOneTime = 150 * time.Millisecond
)

type chartsInput struct {
	Speed float64
}

type chartsResult struct {
	Charts int `json:"charts"`
}

type chartListing struct {
	Charts   int `json:"charts"`
	Outdated int `json:"outdated"`
}

func (l chartListing) WriteText(w io.Writer) error {
	_, err := fmt.Fprintf(w, "%d charts on board; chart %d is out of date\n", l.Charts, l.Outdated)

	return err
}

func (r chartsResult) WriteText(w io.Writer) error {
	_, err := fmt.Fprintf(w, "fetched %d charts\n", r.Charts)

	return err
}

func newCharts() *sealeye.Group {
	return &sealeye.Group{
		Name:     "charts",
		Short:    "work with sea charts",
		Default:  "list",
		Commands: sealeye.Commands{newListCharts(), newFetchCharts()},
	}
}

func newListCharts() *sealeye.Command[sealeye.None, chartListing] {
	return &sealeye.Command[sealeye.None, chartListing]{
		Name:     "list",
		Short:    "list the charts on board",
		Examples: []string{"charts", "charts list"},
		Run: func(context.Context, *sealeye.IO, sealeye.None) (chartListing, error) {
			return chartListing{Charts: chartCount, Outdated: oldChart}, nil
		},
	}
}

func newFetchCharts() *sealeye.Command[chartsInput, chartsResult] {
	return &sealeye.Command[chartsInput, chartsResult]{
		Name:     "fetch",
		Short:    "pretend to download every chart",
		Examples: []string{"charts fetch"},
		Input:    func(b *sealeye.Binder, in *chartsInput) { speedFlag(b, &in.Speed) },
		Run:      fetchCharts,
	}
}

func fetchCharts(ctx context.Context, io *sealeye.IO, in chartsInput) (chartsResult, error) {
	err := io.Do(ctx, "Fetching charts", func(ctx context.Context, task *sealeye.Task) error {
		// A spinner, until it's known how many charts there are.
		task.Detail("asking for the list")

		if err := pause(ctx, findCharts, in.Speed); err != nil {
			return err
		}

		// Now a bar.
		task.Detail("")
		task.Total(chartCount)

		for chart := 1; chart <= chartCount; chart++ {
			if err := pause(ctx, fetchOneTime, in.Speed); err != nil {
				return err
			}

			task.Add(1)

			if chart == oldChart {
				io.Warn("chart %d is out of date", chart)
			}
		}

		return nil
	})
	if err != nil {
		return chartsResult{}, err
	}

	return chartsResult{Charts: chartCount}, nil
}
