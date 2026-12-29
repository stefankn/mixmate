package store

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/stefankn/mixmate/internal/features"
	"github.com/stefankn/mixmate/internal/section"
)

func example(path string) Track {
	part := func(start, end float64) Section {
		return Section{
			Span: section.Span{Start: start, End: end},
			Summary: features.Summary{Tempo: 128, TempoConfidence: 0.9, Key: features.Key{Tonic: 9, Minor: true},
				KeyConfidence: 0.5, Loudness: -9, Brightness: 9.5, Onsets: 5},
			Embedding: []float32{0.6, -0.8},
		}
	}
	return Track{File: File{Path: path, Size: 10, Modified: 20}, Version: 1, Title: "T", Artist: "A", Duration: 45,
		Whole: part(0, 45), Sections: []Section{part(0, 30), part(15, 45)},
		Curve:  features.Curve{Loudness: []float32{-20, -9}, Bass: []float32{-30, -12}, Beat: []float32{0.1, 0.5}},
		Vocals: []float32{0.1, 0.9, 1}, Waveform: []float32{0, 0.25}}
}

func TestSaveAndReopen(t *testing.T) {
	// Spaces and special characters occur in real user folders.
	path := filepath.Join(t.TempDir(), "my music #1 100%", "library.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	want := example("/music/é.mp3")
	for range 2 { // saving again must not duplicate anything
		if err := s.Save(want, "m"); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := s.Tracks("m")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []Track{want}) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestCurrent(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	tr := example("/a.mp3")
	if err := s.Save(tr, "m"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		f       File
		version int
		want    bool
	}{
		{tr.File, 1, true},
		{tr.File, 2, false},
		{File{"/a.mp3", 11, 20}, 1, false},
		{File{"/a.mp3", 10, 21}, 1, false},
		{File{"/b.mp3", 10, 20}, 1, false},
	} {
		if got, err := s.Current(c.f, c.version); err != nil || got != c.want {
			t.Errorf("%+v version %d: got %v, %v", c.f, c.version, got, err)
		}
	}
}

func TestUpgradeKeepsTracks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.db")
	all := migrations
	defer func() { migrations = all }()

	migrations = all[:1]
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	// Save needs the newest tables, so write as the first version did.
	if _, err := s.db.Exec(`INSERT INTO tracks (path, size, modified, version, title, artist, duration, error)
		VALUES ('/a.mp3', 10, 20, 1, 'T', 'A', 45, '')`); err != nil {
		t.Fatal(err)
	}
	s.Close()

	migrations = all
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting("folder", "x"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting("folder", "/music"); err != nil {
		t.Fatal(err)
	}
	folder, err := s.Setting("folder")
	missing, err2 := s.Setting("other")
	tracks, err3 := s.Tracks("m")
	if err != nil || err2 != nil || err3 != nil || folder != "/music" || missing != "" || len(tracks) != 1 {
		t.Errorf("got %q, %q, %d tracks; %v %v %v", folder, missing, len(tracks), err, err2, err3)
	}
	s.Close()

	migrations = all[:1]
	if _, err := Open(path); err == nil {
		t.Error("an older app opened a newer database")
	}
}

func TestRatings(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, p := range []string{"/a", "/b", "/c"} {
		if err := s.Save(example(p), "m"); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range []struct {
		first, second string
		value         int
	}{{"/a", "/b", 1}, {"/a", "/b", -1}, {"/a", "/c", 1}, {"/a", "/c", 0}, {"/b", "/a", 1}} {
		if err := s.Rate(r.first, r.second, r.value); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Rate("/a", "/gone", 1); err == nil {
		t.Error("rated an unknown track")
	}
	// Analysing a track again must not lose its ratings.
	if err := s.Save(example("/a"), "m"); err != nil {
		t.Fatal(err)
	}
	got, err := s.Ratings("/a")
	if err != nil || !reflect.DeepEqual(got, map[string]int{"/b": -1}) {
		t.Errorf("got %v, %v", got, err)
	}
}
