package main

import (
	"context"
	"log"
	"time"

	"github.com/stefankn/mixmate/internal/update"
)

const updateInterval = 24 * time.Hour

// watchUpdates looks for a newer version now and after every interval, until ctx
// ends. A failure, such as no internet, only goes to the log. A test version never
// looks.
func (a *App) watchUpdates(ctx context.Context, latest func(context.Context) (update.Release, error), interval time.Duration) {
	if a.about.Version == "" {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		release, err := latest(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			log.Print(err)
		} else {
			a.offer(release)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// offer shows the release if it is newer than this version.
func (a *App) offer(release update.Release) {
	if !update.Newer(release.Version, a.about.Version) {
		release = update.Release{}
	}
	a.mu.Lock()
	changed := a.update != release
	a.update = release
	a.mu.Unlock()
	if changed {
		a.emit()
	}
}
