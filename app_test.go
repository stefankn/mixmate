package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stefankn/mixmate/internal/features"
	"github.com/stefankn/mixmate/internal/library"
	"github.com/stefankn/mixmate/internal/store"
)

func musicFolder(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func newApp(t *testing.T, database string, analyze library.Analyzer) *App {
	t.Helper()
	a := &App{
		emit:     func() {},
		analyzer: func() (library.Analyzer, error) { return analyze, nil },
	}
	a.open(database)
	t.Cleanup(a.close)
	return a
}

func choose(a *App, folder string) {
	a.pick = func() (string, error) { return folder, nil }
	a.ChooseFolder()
}

func waitFor(t *testing.T, a *App, what string, ok func(State) bool) State {
	t.Helper()
	for range 500 {
		if s := a.State(); ok(s) {
			return s
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no %s: %+v", what, a.State())
	return State{}
}

func idle(s State) bool { return !s.Busy }

func measure(f store.File) (store.Track, error) {
	if strings.Contains(f.Path, "broken") {
		return store.Track{}, errors.New("bad header")
	}
	return store.Track{Title: filepath.Base(f.Path), Artist: "A", Duration: 60,
		Whole: store.Section{Summary: features.Summary{Tempo: 120}, Embedding: []float32{1}}}, nil
}

func TestChooseFolderAndReopen(t *testing.T) {
	database := filepath.Join(t.TempDir(), "library.db")
	music := musicFolder(t, "a.mp3", "b.flac", "broken.wav", "notes.txt")

	a := newApp(t, database, measure)
	if s := a.State(); s.Folder != "" || s.Busy {
		t.Fatalf("first launch: %+v", s)
	}
	choose(a, "") // closing the dialog changes nothing
	if s := a.State(); s.Folder != "" {
		t.Fatalf("got folder %q", s.Folder)
	}
	choose(a, music)
	check := func(s State) {
		t.Helper()
		if s.Folder != music || len(s.Tracks) != 2 || len(s.Failures) != 1 || s.Problem.Message != "" || s.Halted {
			t.Errorf("got %+v", s)
		}
	}
	s := waitFor(t, a, "result", idle)
	check(s)
	if s.Done != 3 || s.Total != 3 || s.Tracks[0].Camelot != "8B" || s.Tracks[0].KeySure {
		t.Errorf("got %+v", s)
	}
	a.close()

	b := newApp(t, database, func(f store.File) (store.Track, error) {
		t.Errorf("%s was analysed again", f.Path)
		return measure(f)
	})
	check(waitFor(t, b, "result after reopening", idle))
}

func TestCancelAndContinue(t *testing.T) {
	names := []string{}
	for _, c := range "abcdefghijklmnopqrstuvwxyz" {
		names = append(names, string(c)+".mp3")
	}
	first, release := make(chan struct{}, 100), make(chan struct{})
	a := newApp(t, filepath.Join(t.TempDir(), "library.db"), func(f store.File) (store.Track, error) {
		first <- struct{}{}
		<-release
		return measure(f)
	})
	choose(a, musicFolder(t, names...))
	<-first
	go func() {
		time.Sleep(50 * time.Millisecond)
		close(release)
	}()
	a.Cancel()
	s := a.State()
	if s.Busy || !s.Halted || len(s.Tracks) == 0 || len(s.Tracks) == len(names) {
		t.Fatalf("after cancelling: busy %v, halted %v, %d tracks", s.Busy, s.Halted, len(s.Tracks))
	}
	a.Scan()
	if s := waitFor(t, a, "result", idle); len(s.Tracks) != len(names) || s.Halted {
		t.Errorf("after continuing: %d tracks, halted %v", len(s.Tracks), s.Halted)
	}
}

func TestFolderProblems(t *testing.T) {
	a := newApp(t, filepath.Join(t.TempDir(), "library.db"), measure)
	for folder, want := range map[string]string{
		filepath.Join(t.TempDir(), "gone"): "can't be found",
		musicFolder(t, "notes.txt"):        "no music",
	} {
		choose(a, folder)
		if s := waitFor(t, a, "result", idle); !strings.Contains(s.Problem.Message, want) {
			t.Errorf("got %+v, want %q", s.Problem, want)
		}
	}
}
