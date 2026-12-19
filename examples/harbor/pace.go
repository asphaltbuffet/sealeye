package main

import (
	"context"
	"time"

	"github.com/asphaltbuffet/sealeye"
)

const (
	slowest = 0.1
	fastest = 10
)

// speedFlag adds --speed, for commands that only pretend to be busy.
func speedFlag(b *sealeye.Binder, speed *float64) {
	*speed = 1
	b.Flag(speed, "speed", "", "how fast to go; 0.5 is half speed", sealeye.Range(slowest, fastest))
}

// pause waits for d, adjusted for speed, or until ctx is cancelled.
func pause(ctx context.Context, d time.Duration, speed float64) error {
	timer := time.NewTimer(time.Duration(float64(d) / speed))
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
