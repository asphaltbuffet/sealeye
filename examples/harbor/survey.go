package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/asphaltbuffet/sealeye"
)

var errFog = errors.New("too foggy to count")

type surveyInput struct {
	Boats int
	Speed float64
}

// crowdedOver is how many seals a haul-out takes before the survey says it is
// crowded.
const crowdedOver = 30

type siteCount struct {
	Site  string `json:"site"`
	Seals int    `json:"seals"`
	Error string `json:"error,omitempty"`
}

type surveyResult struct {
	Sites    []siteCount      `json:"sites"`
	Warnings sealeye.Warnings `json:"warnings"`
}

func (r surveyResult) WriteText(w io.Writer) error {
	paint := sealeye.Paint(w)
	table := sealeye.NewTable(w)

	for _, s := range r.Sites {
		role, mark, text := sealeye.RoleGood, "✓", fmt.Sprintf("%d seals", s.Seals)
		if s.Error != "" {
			role, mark, text = sealeye.RoleError, "✗", s.Error
		}

		table.Row(paint(role, mark)+" "+s.Site, paint(role, text))
	}

	if err := table.Flush(); err != nil {
		return err
	}

	return r.Warnings.Print(w)
}

func newSurvey() *sealeye.Command[surveyInput, surveyResult] {
	return &sealeye.Command[surveyInput, surveyResult]{
		Name:     "survey",
		Short:    "count the seals at every site",
		Long:     "Count the seals at every site.\n\nOne site is always too foggy, so the survey ends with an error.",
		Examples: []string{"survey", "survey --boats 4 --speed 0.5"},
		Input: func(b *sealeye.Binder, in *surveyInput) {
			in.Boats = 2
			b.Flag(&in.Boats, "boats", "b", "how many sites to visit at once", sealeye.Range(1, len(allSites())))
			speedFlag(b, &in.Speed)
		},
		Run: survey,
	}
}

func survey(ctx context.Context, io *sealeye.IO, in surveyInput) (surveyResult, error) {
	todo := camps()
	result := surveyResult{Sites: make([]siteCount, len(todo))}

	err := io.Tasks(ctx, func(ctx context.Context, list *sealeye.TaskList) error {
		tasks := make([]*sealeye.Task, len(todo))
		for i, c := range todo {
			tasks[i] = list.Add(c.site)
		}

		var wg sync.WaitGroup

		boats := make(chan struct{}, in.Boats)

		for i, c := range todo {
			boats <- struct{}{} // wait until a boat is free

			if ctx.Err() != nil {
				break
			}

			tasks[i].Start()
			wg.Go(func() {
				result.Sites[i] = visit(ctx, tasks[i], c, in.Speed)
				<-boats
			})
		}

		wg.Wait()

		return ctx.Err()
	})
	if err != nil {
		return surveyResult{}, err
	}

	for _, s := range result.Sites {
		if s.Seals > crowdedOver {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("%s is crowded: %d seals on the haul-out", s.Site, s.Seals))
		}
	}

	failed := 0

	for _, s := range result.Sites {
		if s.Error != "" {
			failed++
		}
	}

	if failed > 0 {
		// The other counts are still good, so print them too.
		return result, sealeye.KeepResult(fmt.Errorf("%d of %d sites failed", failed, len(todo)))
	}

	return result, nil
}

// visit counts one site's seals, photo by photo.
func visit(ctx context.Context, task *sealeye.Task, c camp, speed float64) siteCount {
	err := count(ctx, task, c, speed)
	if ctx.Err() != nil {
		task.Fail("stopped")

		return siteCount{}
	}

	if err != nil {
		task.Fail(err.Error())

		return siteCount{Site: c.site, Error: err.Error()}
	}

	task.Done(fmt.Sprintf("%d seals", c.seals))

	return siteCount{Site: c.site, Seals: c.seals}
}

func count(ctx context.Context, task *sealeye.Task, c camp, speed float64) error {
	if c.fog > 0 {
		task.Detail("looking for the rock")

		if err := pause(ctx, c.fog, speed); err != nil {
			return err
		}

		return errFog
	}

	task.Total(int64(c.photos))

	for range c.photos {
		if err := pause(ctx, c.perPhoto, speed); err != nil {
			return err
		}

		task.Add(1)
	}

	return nil
}
