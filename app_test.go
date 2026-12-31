package main

import (
	"errors"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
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

// choose adds a folder.
func choose(a *App, folder string) {
	a.pick = func(string) (string, error) { return folder, nil }
	a.AddFolder()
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
	if s := a.State(); len(s.Folders) != 0 || s.Busy {
		t.Fatalf("first launch: %+v", s)
	}
	choose(a, "") // closing the dialog changes nothing
	if s := a.State(); len(s.Folders) != 0 {
		t.Fatalf("got folders %+v", s.Folders)
	}
	choose(a, music)
	check := func(s State) {
		t.Helper()
		if len(s.Folders) != 1 || s.Folders[0] != (Folder{Path: music, Name: filepath.Base(music), Tracks: 2}) || len(s.Tracks) != 2 || len(s.Failures) != 1 || s.Problem.Code != "" || s.Halted {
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

func paths(s State) []string {
	out := []string{}
	for _, r := range s.Tracks {
		out = append(out, r.Path)
	}
	return out
}

func TestSeveralFolders(t *testing.T) {
	database := filepath.Join(t.TempDir(), "library.db")
	pop, empty, gone := musicFolder(t, "a.mp3", "b.mp3"), musicFolder(t, "notes.txt"), filepath.Join(t.TempDir(), "gone")
	inside := filepath.Join(pop, "inside")
	if err := os.Mkdir(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inside, "c.mp3"), []byte("c"), 0o644); err != nil {
		t.Fatal(err)
	}
	beside := pop + " 2" // its name starts with that of the other folder
	if err := os.Mkdir(beside, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"d.mp3", "broken.mp3"} {
		if err := os.WriteFile(filepath.Join(beside, name), []byte("d"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := newApp(t, database, measure)
	for _, folder := range []string{gone, empty, pop, inside, beside, pop} { // the last one is already there
		choose(a, folder)
		waitFor(t, a, "result", idle)
	}
	check := func(a *App) {
		t.Helper()
		s := waitFor(t, a, "result", idle)
		if len(s.Folders) != 5 || len(s.Tracks) != 4 || len(s.Failures) != 1 || s.Problem.Code != "" {
			t.Fatalf("got %+v", s)
		}
		for i, want := range []struct {
			path, problem string
			tracks        int
		}{{gone, "folder-missing", 0}, {empty, "no-music", 0}, {pop, "", 3}, {inside, "", 1}, {beside, "", 1}} {
			if f := s.Folders[i]; f.Path != want.path || f.Problem.Code != want.problem || f.Tracks != want.tracks {
				t.Errorf("got %+v, want %+v", f, want)
			}
		}
	}
	check(a)
	a.close()
	a = newApp(t, database, func(f store.File) (store.Track, error) {
		t.Errorf("%s was analysed again", f.Path)
		return measure(f)
	})
	check(a)

	// Tracks that are also in another folder stay.
	a.RemoveFolder(pop)
	a.RemoveFolder(filepath.Join(pop, "unknown"))
	s := a.State()
	if want := []string{filepath.Join(beside, "d.mp3"), filepath.Join(inside, "c.mp3")}; len(s.Folders) != 4 || !slices.Equal(paths(s), want) || s.Busy {
		t.Errorf("after removing a folder: %+v", s)
	}
	a.RemoveFolder(beside)
	if s := a.State(); len(s.Failures) != 0 || len(s.Tracks) != 1 {
		t.Errorf("after removing a folder with a damaged file: %+v", s)
	}
	choose(a, pop) // nothing is analysed again
	if s := waitFor(t, a, "result", idle); len(s.Tracks) != 3 {
		t.Errorf("after adding a folder again: %+v", s)
	}
	for _, folder := range []string{gone, empty, pop, inside} {
		a.RemoveFolder(folder)
	}
	a.Scan()
	if s := a.State(); len(s.Folders) != 0 || len(s.Tracks) != 0 || s.Busy {
		t.Errorf("without folders: %+v", s)
	}
	a.close()
	if s := newApp(t, database, measure).State(); len(s.Folders) != 0 {
		t.Errorf("folders are back after a restart: %+v", s.Folders)
	}
}

func TestRemoveFolderDuringAnalysis(t *testing.T) {
	started, release := make(chan struct{}, 100), make(chan struct{})
	a := newApp(t, filepath.Join(t.TempDir(), "library.db"), func(f store.File) (store.Track, error) {
		started <- struct{}{}
		<-release
		return measure(f)
	})
	stays, goes := musicFolder(t, "a.mp3", "b.mp3"), musicFolder(t, "c.mp3", "d.mp3")
	choose(a, stays)
	<-started
	go func() {
		time.Sleep(50 * time.Millisecond)
		close(release)
	}()
	choose(a, goes)
	a.RemoveFolder(goes)
	if s := waitFor(t, a, "result", idle); len(s.Folders) != 1 || len(s.Tracks) != 2 || s.Halted {
		t.Errorf("got %+v", s)
	}
}

// Version 0.1.0 had one folder.
func TestFolderOfOldVersion(t *testing.T) {
	database := filepath.Join(t.TempDir(), "library.db")
	music := musicFolder(t, "a.mp3")
	s, err := store.Open(database)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting("folder", music); err != nil {
		t.Fatal(err)
	}
	s.Close()
	a := newApp(t, database, measure)
	if s := waitFor(t, a, "result", idle); len(s.Folders) != 1 || s.Folders[0].Path != music || len(s.Tracks) != 1 {
		t.Errorf("got %+v", s)
	}
	a.RemoveFolder(music)
	a.close()
	if s := newApp(t, database, measure).State(); len(s.Folders) != 0 {
		t.Errorf("the old folder came back: %+v", s.Folders)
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
		case "query.mp3":
			tr.Vocals = []float32{0, 0, 0, 0, 1, 1, 1, 1}
			tr.Waveform = []float32{0, 0.1, 0.4}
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
	if v := r.Vocals; len(v) != 2 || v[0].Level != 0 || v[1].Level != 2 || v[0].End != v[1].Start || v[1].End != 60 {
		t.Errorf("got vocals %+v", v)
	}
	if !slices.Equal(r.Waveform, []int{0, 25, 100}) {
		t.Errorf("got waveform %v", r.Waveform)
	}
	if m := a.Matches(near); m.Vocals == nil || m.Waveform == nil || len(m.Vocals)+len(m.Waveform) != 0 {
		t.Errorf("a track of an older version: got %+v, %v", m.Vocals, m.Waveform)
	}
	places := a.Map()
	if len(places) != 3 || places[0].Path != far {
		t.Errorf("got map %+v", places)
	}
	if again := a.Map(); &again[0] != &places[0] {
		t.Error("calculated the same map twice")
	}
	if err := a.Rate(query, near, 1); err != nil {
		t.Fatal(err)
	}
	if err := a.Rate(query, near, 5); err == nil {
		t.Error("accepted a rating of 5")
	}
	// Older versions also saved weights, which no longer count.
	if err := a.store.SetSetting("matching", `{"sound":0,"key":0,"tempo":0,"energy":1,"blendOnly":false}`); err != nil {
		t.Fatal(err)
	}
	if again := a.Matches(query); again.Matches[0].Score != r.Matches[0].Score {
		t.Errorf("old weights changed the score from %v to %v", r.Matches[0].Score, again.Matches[0].Score)
	}
	o := a.Options()
	if o.BlendOnly {
		t.Errorf("options of an older version: %+v", o)
	}
	o.BlendOnly = true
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
	if got := a.State().Language; got != "en" {
		t.Errorf("default language is %q", got)
	}
	if err := a.SetLanguage("fr"); err == nil {
		t.Error("accepted an unknown language")
	}
	if err := a.SetLanguage("nl"); err != nil {
		t.Fatal(err)
	}
	var title string
	a.pick = func(s string) (string, error) { title = s; return "", nil }
	a.AddFolder()
	if title != "Kies een map met muziek" {
		t.Errorf("dialog title is %q", title)
	}
	a.close()
	if got := newApp(t, database, measure).State().Language; got != "nl" {
		t.Errorf("language after a restart is %q", got)
	}
}

func TestCorrect(t *testing.T) {
	database := filepath.Join(t.TempDir(), "library.db")
	a := newApp(t, database, measure)
	music := musicFolder(t, "a.mp3", "b.mp3")
	choose(a, music)
	waitFor(t, a, "result", idle)
	first, second := filepath.Join(music, "a.mp3"), filepath.Join(music, "b.mp3")

	for _, bad := range []struct {
		path  string
		tempo float64
		key   string
	}{{first, 5, ""}, {first, 500, ""}, {first, 0, "H major"}, {filepath.Join(music, "gone.mp3"), 90, ""}} {
		if err := a.Correct(bad.path, bad.tempo, bad.key); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	if err := a.Correct(second, 90, "F# minor"); err != nil {
		t.Fatal(err)
	}
	check := func(a *App) {
		t.Helper()
		m := a.Matches(first).Matches[0]
		r := m.Track
		if m.To != 90 || r.Tempo != 90 || r.Key != "F# minor" || r.Camelot != "11A" || !r.KeySure || !r.TempoCorrected ||
			!r.KeyCorrected || r.MeasuredTempo != 120 || r.MeasuredKey != "C major" || r.MeasuredKeySure {
			t.Errorf("got %+v", m)
		}
	}
	check(a)

	// A changed file is analysed again, and keeps its correction.
	if err := os.WriteFile(second, []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.Scan()
	if s := waitFor(t, a, "result", idle); s.Done != 1 {
		t.Errorf("analysed %d files", s.Done)
	}
	check(a)
	a.close()
	b := newApp(t, database, measure)
	waitFor(t, b, "result after reopening", idle)
	check(b)

	if err := b.Correct(second, 0, ""); err != nil {
		t.Fatal(err)
	}
	if r := b.Matches(second).Track; r.Tempo != 120 || r.Key != "C major" || r.KeySure || r.TempoCorrected || r.KeyCorrected {
		t.Errorf("after undoing: %+v", r)
	}
}

func TestAbout(t *testing.T) {
	old := settings
	defer func() { settings = old }()
	if v := about().Version; v != "" {
		t.Errorf("wails.json has version %q; only tools/package should fill it in", v)
	}
	settings = []byte(`{"info": {"productVersion": "1.2.3"}}`)
	if v := about().Version; v != "1.2.3" {
		t.Errorf("version %q", v)
	}
}
