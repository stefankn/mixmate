package main

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stefankn/mixmate/internal/update"
)

func TestUpdates(t *testing.T) {
	a := newApp(t, filepath.Join(t.TempDir(), "library.db"), measure)
	a.about.Version = "0.2.0"
	next := update.Release{Version: "0.3.0", URL: "https://example.com/v0.3.0"}
	type answer struct {
		release update.Release
		err     error
	}
	answers := []answer{
		{err: errors.New("no internet")},
		{release: update.Release{Version: "0.2.0"}},
		{release: next},
		{err: errors.New("no internet")}, // keeps what was found
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	want := []update.Release{{}, {}, {}, next, next} // before each lookup
	calls := 0
	a.watchUpdates(ctx, func(context.Context) (update.Release, error) {
		if got := a.State().Update; got != want[calls] {
			t.Errorf("before lookup %d: got %+v", calls, got)
		}
		calls++
		if calls > len(answers) {
			cancel()
			return update.Release{}, ctx.Err()
		}
		return answers[calls-1].release, answers[calls-1].err
	}, time.Millisecond)
	if calls != len(want) {
		t.Errorf("looked %d times", calls)
	}
}

func TestTestVersionDoesNotLookForUpdates(t *testing.T) {
	a := newApp(t, filepath.Join(t.TempDir(), "library.db"), measure)
	a.watchUpdates(context.Background(), func(context.Context) (update.Release, error) {
		t.Error("looked for an update")
		return update.Release{}, nil
	}, time.Hour)
}
