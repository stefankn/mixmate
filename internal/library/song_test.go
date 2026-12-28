package library

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/stefankn/mixmate/internal/store"
)

func TestWithoutStems(t *testing.T) {
	path := func(p string) store.File { return store.File{Path: filepath.FromSlash(p)} }
	got := withoutStems([]store.File{
		path("/m/a.mp3"), path("/m/bass.mp3"),
		path("/m/a/vocals.wav"), path("/m/a/Accompaniment.wav"), path("/m/a/remix.wav"),
	})
	want := []store.File{path("/m/a.mp3"), path("/m/bass.mp3"), path("/m/a/remix.wav")}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestSongs(t *testing.T) {
	got := Songs([]store.Track{
		{Artist: "Wes", Title: "Alane"},
		{Title: "01 - Wes - Alane (Radio Mix)"},
		{Artist: "The Lighthouse Family", Title: "High"},
		{Title: "01 - Lighthouse Family - High (7'' Edit)"},
		{Artist: "Shaggy", Title: "Angel"},
		{Artist: "Sarah McLachlan", Title: "Angel"},
		{Artist: "Eternal", Title: "Angel Of Mine"},
		{Title: "02 - Gigi D’Agostino - La Passion (L'Amour Toujours LP Mix)"},
		{Title: "01 - Gigi D'Agostino - L'Amour Toujours"},
		{Title: "05 - Wes - Alane (A Capella)"},
	})
	if want := []int{1, 1, 2, 2, 3, 4, 5, 6, 7, 1}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestNames(t *testing.T) {
	for in, want := range map[string][2]string{
		"01 - Janet - Janet - Together Again (Radio Edit)": {"Janet", "Together Again (Radio Edit)"},
		"03. - Artist - Song":                              {"Artist", "Song"},
		"just_a_name":                                      {"", "just_a_name"},
		"1999":                                             {"", "1999"},
	} {
		if a, title := Names(store.Track{Title: in}); a != want[0] || title != want[1] {
			t.Errorf("%q: got %q, %q", in, a, title)
		}
	}
}
