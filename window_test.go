package main

import (
	"path/filepath"
	"testing"
)

func TestWindow(t *testing.T) {
	database := filepath.Join(t.TempDir(), "library.db")
	if got := readWindow(database); got != defaultWindow {
		t.Errorf("first start: %+v", got)
	}
	a := newApp(t, database, measure)
	want := Window{Width: 900, Height: 1200, Maximised: true}
	a.storeWindow(want)
	a.close()
	if got := readWindow(database); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}

	a = newApp(t, database, measure)
	a.storeWindow(Window{Width: 10, Height: 10})
	if got := savedWindow(a.store); got != defaultWindow {
		t.Errorf("far too small: %+v", got)
	}

	if got := want.within(1440, 900); got.Width != 900 || got.Height != 900 {
		t.Errorf("on a smaller screen: %+v", got)
	}
	if got := want.within(0, 0); got != want {
		t.Errorf("on an unknown screen: %+v", got)
	}
}
