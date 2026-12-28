package main

import (
	"errors"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stefankn/mixmate/internal/features"
	"github.com/stefankn/mixmate/internal/library"
	"github.com/stefankn/mixmate/internal/section"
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
	a.pick = func(string) (string, error) { return folder, nil }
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
		if s.Folder != music || len(s.Tracks) != 2 || len(s.Failures) != 1 || s.Problem.Code != "" || s.Halted {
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
		filepath.Join(t.TempDir(), "gone"): "folder-missing",
		musicFolder(t, "notes.txt"):        "no-music",
	} {
		choose(a, folder)
		if s := waitFor(t, a, "result", idle); s.Problem.Code != want {
			t.Errorf("got %+v, want %q", s.Problem, want)
		}
	}
}

func TestMatches(t *testing.T) {
	database := filepath.Join(t.TempDir(), "library.db")
	a := newApp(t, database, func(f store.File) (store.Track, error) {
		tr, _ := measure(f)
		switch name := filepath.Base(f.Path); name {
		case "near.mp3":
			tr.Whole.Tempo = 124
		case "far.mp3":
			tr.Whole.Tempo = 170
		}
		tr.Sections = []store.Section{
			{Span: section.Span{Start: 0, End: 30}, Summary: features.Summary{Loudness: -20}, Embedding: []float32{1}},
			{Span: section.Span{Start: 15, End: 45}, Summary: features.Summary{Loudness: -9}, Embedding: []float32{1}},
		}
		return tr, nil
	})
	var revealed string
	a.reveal = func(p string) error { revealed = p; return nil }
	music := musicFolder(t, "query.mp3", "near.mp3", "far.mp3")
	choose(a, music)
	waitFor(t, a, "result", idle)
	query, near, far := filepath.Join(music, "query.mp3"), filepath.Join(music, "near.mp3"), filepath.Join(music, "far.mp3")

	r := a.Matches(query)
	if r.Track.Path != query || r.Track.Highlight != 15 || len(r.Matches) != 2 || r.Matches[0].Track.Path != near ||
		!r.Matches[0].Blends || r.Matches[0].From != 120 || r.Matches[0].To != 124 || r.Matches[1].Blends {
		t.Fatalf("got %+v", r)
	}
	if err := a.Rate(query, near, 1); err != nil {
		t.Fatal(err)
	}
	if err := a.Rate(query, near, 5); err == nil {
		t.Error("accepted a rating of 5")
	}
	o := a.Options()
	if o.Sound != 0.45 {
		t.Errorf("default options: %+v", o)
	}
	o.Tempo, o.BlendOnly, o.HideHelp = 0, true, true
	if err := a.SetOptions(o); err != nil {
		t.Fatal(err)
	}
	if got := a.Options(); got != o {
		t.Errorf("got %+v, want %+v", got, o)
	}
	if r = a.Matches(query); len(r.Matches) != 1 || r.Matches[0].Rating != 1 {
		t.Errorf("got %+v", r)
	}
	if got := a.Matches(filepath.Join(music, "gone.mp3")); got.Track.Path != "" || len(got.Matches) != 0 {
		t.Errorf("unknown track: %+v", got)
	}

	if err := a.Reveal(far); err != nil || revealed != far {
		t.Errorf("revealed %q, %v", revealed, err)
	}
	outside := filepath.Join(musicFolder(t, "secret.mp3"), "secret.mp3")
	if err := a.Reveal(outside); err == nil {
		t.Error("revealed a file outside the library")
	}
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		a.serveAudio(w, httptest.NewRequest("GET", "/audio?path="+url.QueryEscape(path), nil))
		return w
	}
	if w := get(near); w.Code != 200 || w.Body.String() != "near.mp3" || w.Header().Get("Content-Type") != "audio/mpeg" {
		t.Errorf("got %d %q %v", w.Code, w.Body, w.Header())
	}
	if w := get(outside); w.Code != 404 {
		t.Errorf("served a file outside the library: %d", w.Code)
	}

	a.close()
	if got := newApp(t, database, measure).Options(); got != o {
		t.Errorf("after a restart: got %+v, want %+v", got, o)
	}
}

func TestLanguage(t *testing.T) {
	database := filepath.Join(t.TempDir(), "library.db")
	a := newApp(t, database, measure)
	if got := a.State().Language; got != "nl" {
		t.Errorf("default language is %q", got)
	}
	if err := a.SetLanguage("fr"); err == nil {
		t.Error("accepted an unknown language")
	}
	if err := a.SetLanguage("en"); err != nil {
		t.Fatal(err)
	}
	var title string
	a.pick = func(s string) (string, error) { title = s; return "", nil }
	a.ChooseFolder()
	if title != "Choose your music folder" {
		t.Errorf("dialog title is %q", title)
	}
	a.close()
	if got := newApp(t, database, measure).State().Language; got != "en" {
		t.Errorf("language after a restart is %q", got)
	}
}
