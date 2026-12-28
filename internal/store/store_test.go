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
		Whole: part(0, 45), Sections: []Section{part(0, 30), part(15, 45)}}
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
	if err := s.Save(example("/a.mp3"), "m"); err != nil {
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
