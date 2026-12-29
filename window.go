package main

import (
	"context"
	"encoding/json"
	"log"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/stefankn/mixmate/internal/store"
)

const leastWidth, leastHeight = 640, 480

// Window is the size of the window, saved as the setting "window". The size is
// that of the normal window, also if it is maximised.
type Window struct {
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximised bool `json:"maximised"`
}

var defaultWindow = Window{Width: 1100, Height: 760}

// readWindow returns the saved window. It is needed before the window exists, so
// before App opens the database. App also reports any problem with that.
func readWindow(database string) Window {
	s, err := store.Open(database)
	if err != nil {
		return defaultWindow
	}
	defer s.Close()
	return savedWindow(s)
}

func savedWindow(s *store.Store) Window {
	saved, err := s.Setting("window")
	w := Window{}
	if err != nil || json.Unmarshal([]byte(saved), &w) != nil || w.Width < leastWidth || w.Height < leastHeight {
		return defaultWindow
	}
	return w
}

// within makes the window fit on a screen, which can be smaller than last time.
func (w Window) within(width, height int) Window {
	if width >= leastWidth && height >= leastHeight {
		w.Width, w.Height = min(w.Width, width), min(w.Height, height)
	}
	return w
}

// restoreWindow sets the exact size. On a Mac the window is created without
// counting the title bar, so it would otherwise grow at every start.
func restoreWindow(ctx context.Context, w Window) {
	if w.Maximised {
		return
	}
	screens, err := runtime.ScreenGetAll(ctx)
	if err != nil {
		log.Print(err)
	}
	for _, s := range screens {
		if s.IsCurrent {
			w = w.within(s.Size.Width, s.Size.Height)
		}
	}
	runtime.WindowSetSize(ctx, w.Width, w.Height)
	runtime.WindowCenter(ctx)
}

// saveWindow remembers the window when the app closes. A minimised or full-screen
// window says nothing about the size to start with, so the last one is kept.
func (a *App) saveWindow(ctx context.Context) {
	if a.store == nil || runtime.WindowIsFullscreen(ctx) || runtime.WindowIsMinimised(ctx) {
		return
	}
	w := savedWindow(a.store)
	w.Maximised = runtime.WindowIsMaximised(ctx)
	if !w.Maximised {
		w.Width, w.Height = runtime.WindowGetSize(ctx)
	}
	a.storeWindow(w)
}

func (a *App) storeWindow(w Window) {
	data, err := json.Marshal(w)
	if err == nil {
		err = a.store.SetSetting("window", string(data))
	}
	if err != nil {
		log.Print(err) // not worth keeping the app open for
	}
}
