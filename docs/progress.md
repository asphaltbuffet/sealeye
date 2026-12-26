# Progress

To show that work is going on, use `io.Do`. If the work has several parts, use `io.Tasks`. Both print to stderr.
`--quiet` and `--json` hide both.

- [One task](#one-task)
- [Several tasks](#several-tasks)
- [In a pipe](#in-a-pipe)
- [How it looks](#how-it-looks)
- [Printing meanwhile](#printing-meanwhile)

## One task

`Do` shows a spinner until the task knows its total, and then a bar:

<!-- harbor: charts.go -->
```go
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
```

![A spinner that becomes a progress bar, with a warning above it](images/charts.gif)

To follow a copy, give the task to `io.TeeReader`.

## Several tasks

`Tasks` shows one row for each task. Tasks may run in parallel:

![A survey of four sites: two run at a time, with a bar or a spinner for each](images/survey.gif)

<!-- harbor: survey.go -->
```go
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
```

## In a pipe

Without a terminal, or with `--plain`, the same survey prints lines:

<!-- harbor -->
```console
$ harbor survey
north-pier
sandbar
north-pier: done (14 seals)
kelp-point
sandbar: done (25 seals)
fog-rock
fog-rock: failed (too foggy to count)
kelp-point: done (31 seals)
✓ north-pier  14 seals
✓ sandbar     25 seals
✓ kelp-point  31 seals
✗ fog-rock    too foggy to count
warning: kelp-point is crowded: 31 seals on the haul-out
harbor: 1 of 4 sites failed
```

The last line and the exit code come from [`KeepResult`](output.md#errors-and-exit-codes).

## How it looks

Animation and colour need a `UI`, which draws the display and styles text. `charmui` is one, styled with
[Lip Gloss](https://github.com/charmbracelet/lipgloss) in your terminal's own 16 colours:

```go
app := &sealeye.App{Name: "hello", UI: charmui.New()}
```

Without a `UI`, each task prints a line when it starts and one when it ends. The same happens with `--plain`, in a
pipe, in a test and on a `TERM=dumb` terminal. `NO_COLOR` turns off colour, also in help and messages.

To draw it your own way, implement `sealeye.UI`.

## Printing meanwhile

The display disappears when the work is done. Until then, print through `io`. Whole lines appear above the
display, and prompts pause it. Anything written to `os.Stderr` directly garbles it.

If you give `io.Err` to a child process, it writes to a pipe, so it may show less than on a terminal.

Next: [Prompts](prompts.md)
