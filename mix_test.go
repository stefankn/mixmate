package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stefankn/mixmate/internal/store"
)

func mixPaths(m Mix) []string {
	out := []string{}
	for _, s := range m.Steps {
		out = append(out, s.Match.Track.Path)
	}
	return out
}

func mixTracks(m Mix) []MixTrack {
	out := []MixTrack{}
	for _, s := range m.Steps {
		out = append(out, MixTrack{s.Match.Track.Path, s.Locked})
	}
	return out
}

func TestMix(t *testing.T) {
	database := filepath.Join(t.TempDir(), "library.db")
	analyze := func(f store.File) (store.Track, error) {
		tr, _ := measure(f)
		n := 0
		fmt.Sscanf(filepath.Base(f.Path), "%d", &n)
		tr.Duration = 200
		tr.Whole.Tempo, tr.Whole.Loudness = 90+float64(n), float64(n)
		return tr, nil
	}
	a := newApp(t, database, analyze)
	if m := a.Mix(); len(m.Steps) != 0 || m.Options != defaultMix {
		t.Fatalf("first launch: %+v", m)
	}
	names := []string{"40 (Instrumental).mp3"}
	for n := range 40 {
		names = append(names, fmt.Sprintf("%02d.mp3", n))
	}
	music := musicFolder(t, names...)
	choose(a, music)
	waitFor(t, a, "result", idle)

	must := func(m Mix, err error) Mix {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	o := MixOptions{Minutes: 30, Part: 90}
	for _, bad := range []MixOptions{{Minutes: 0, Part: 90}, {Minutes: 1e9, Part: 90}, {Minutes: 30, Part: 10}} {
		if _, err := a.MakeMix(bad); err != errMixOptions {
			t.Errorf("%+v gave %v", bad, err)
		}
	}
	first := must(a.MakeMix(o))
	if len(first.Steps) < 9 || first.Short || first.Steps[1].Match.Score == 0 || first.Steps[1].Match.From == 0 {
		t.Fatalf("got %+v", first)
	}
	if slices.Contains(mixPaths(first), filepath.Join(music, names[0])) {
		t.Error("uses an instrumental")
	}
	if again := must(a.MakeMix(o)); slices.Equal(mixPaths(first), mixPaths(again)) {
		t.Error("asking again gave the same mix")
	}

	// A locked track stays and a removed one stays away.
	m := a.Mix()
	list := mixTracks(m)
	gone := list[5].Path
	list = slices.Delete(list, 5, 6)
	list[2].Locked = true
	m = must(a.ChangeMix(list, []string{gone}))
	if len(m.Steps) != len(list) || !m.Steps[2].Locked || len(m.Removed) != 1 {
		t.Fatalf("got %+v", m)
	}
	for range 5 {
		m = must(a.MakeMix(o))
		if m.Steps[2].Match.Track.Path != list[2].Path || !m.Steps[2].Locked || slices.Contains(mixPaths(m), gone) {
			t.Errorf("got %v", mixPaths(m))
		}
	}

	choices := a.MixChoices(mixPaths(m)[1])
	if len(choices) != 40-len(m.Steps) || choices[0].Before == 0 || choices[0].After == 0 {
		t.Errorf("got %+v", choices)
	}
	if len(a.MixChoices(choices[0].Path)) != 0 || len(a.MixChoices("gone.mp3")) != 0 {
		t.Error("gave choices for a track that is not in the mix")
	}
	twice := append(mixTracks(m), mixTracks(m)[0])
	for _, bad := range [][]MixTrack{twice, {{Path: "gone.mp3"}}} {
		if _, err := a.ChangeMix(bad, nil); err != errMixTracks {
			t.Errorf("accepted %+v: %v", bad, err)
		}
	}

	a.close()
	b := newApp(t, database, analyze)
	waitFor(t, b, "result after reopening", idle)
	if got := b.Mix(); !slices.Equal(mixPaths(got), mixPaths(m)) || got.Options != o || len(got.Removed) != 1 {
		t.Errorf("after a restart: %+v", got)
	}
	if m = must(b.ChangeMix(nil, nil)); len(m.Steps) != 0 || m.Removed == nil {
		t.Errorf("emptied: %+v", m)
	}
}

// Tracks of a folder that is away stay in the mix.
func TestMixWithMissingTracks(t *testing.T) {
	analyze := func(f store.File) (store.Track, error) {
		tr, _ := measure(f)
		tr.Title = strings.TrimSuffix(tr.Title, ".mp3")
		tr.Duration = 200
		return tr, nil
	}
	a := newApp(t, filepath.Join(t.TempDir(), "library.db"), analyze)
	stays, goes := musicFolder(t, "a.mp3", "b.mp3", "c.mp3", "same.mp3"), musicFolder(t, "x.mp3", "y.mp3", "z.mp3", "same.mp3")
	for _, folder := range []string{stays, goes} {
		choose(a, folder)
		waitFor(t, a, "result", idle)
	}
	in := func(folder, name string) string { return filepath.Join(folder, name+".mp3") }
	first := []MixTrack{{in(goes, "x"), false}, {in(stays, "a"), false}, {in(goes, "same"), true}, {in(stays, "b"), true}}
	if _, err := a.ChangeMix(first, []string{in(goes, "z"), in(stays, "c")}); err != nil {
		t.Fatal(err)
	}
	a.RemoveFolder(goes)

	m := a.Mix()
	if !slices.Equal(mixTracks(m), first) || len(m.Removed) != 1 {
		t.Fatalf("got %+v", m)
	}
	x, second, same, last := m.Steps[0], m.Steps[1], m.Steps[2], m.Steps[3]
	if !x.Missing || x.Match.Track.Title != "x" || x.Match.Track.Artist != "A" || second.Missing || second.Start != 0 ||
		!same.Missing || last.Missing || last.Start == 0 || last.Match.Score == 0 || last.Match.Track.Title != "b" {
		t.Errorf("got %+v", m.Steps)
	}

	// Another version of a missing song may be added, and the mix can still be changed
	// when the missing one is back.
	changed := append(slices.Clone(first), MixTrack{in(stays, "same"), false})
	if _, err := a.ChangeMix(changed, []string{in(stays, "c")}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ChangeMix(append(slices.Clone(changed), first[0]), nil); err != errMixTracks {
		t.Errorf("accepted a missing track twice: %v", err)
	}
	if _, err := a.ChangeMix(append(slices.Clone(changed), MixTrack{in(goes, "y"), false}), nil); err != errMixTracks {
		t.Errorf("accepted a new track that is missing: %v", err)
	}
	choose(a, goes)
	waitFor(t, a, "result", idle)
	if m = a.Mix(); len(m.Removed) != 2 || slices.ContainsFunc(m.Steps, func(s MixStep) bool { return s.Missing }) {
		t.Errorf("after adding the folder again: %+v", m)
	}
	if _, err := a.ChangeMix(changed[1:], nil); err != nil {
		t.Errorf("can't change a mix with two versions of a song: %v", err)
	}

	// A new plan keeps a locked track that is missing, and drops the others.
	if _, err := a.ChangeMix(first, nil); err != nil {
		t.Fatal(err)
	}
	a.RemoveFolder(goes)
	m, err := a.MakeMix(MixOptions{Minutes: 10, Part: 90})
	if err != nil {
		t.Fatal(err)
	}
	if got := mixPaths(m); !slices.Contains(got, in(goes, "same")) || slices.Contains(got, in(goes, "x")) || !slices.Contains(got, in(stays, "b")) {
		t.Errorf("got %v", got)
	}
}

// Both languages must have the same texts, and the page may only use those.
func TestTexts(t *testing.T) {
	read := func(name string) string {
		data, err := frontend.ReadFile("frontend/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	page := read("texts.js")
	start := regexp.MustCompile(`(?m)^  (nl|en): \{$`).FindAllStringIndex(page, -1)
	if len(start) != 2 {
		t.Fatal("texts.js has another shape")
	}
	names := func(part string) []string {
		var out []string
		for _, m := range regexp.MustCompile(`(?m)^    "?([\w-]+)"?: `).FindAllStringSubmatch(part, -1) {
			out = append(out, m[1])
		}
		slices.Sort(out)
		return out
	}
	nl, en := names(page[start[0][1]:start[1][0]]), names(page[start[1][1]:])
	if !slices.Equal(nl, en) || len(slices.Compact(slices.Clone(en))) != len(en) {
		t.Errorf("the languages differ or repeat a name:\n%v\n%v", nl, en)
	}
	used := regexp.MustCompile(`data-(?:text|label|title)="([\w-]+)"|\btext\("([\w-]+)"`)
	for _, file := range []string{"index.html", "app.js", "matches.js", "map.js", "mix.js", "player.js", "projects.js"} {
		for _, m := range used.FindAllStringSubmatch(read(file), -1) {
			if name := m[1] + m[2]; !slices.Contains(en, name) {
				t.Errorf("%s uses the unknown text %q", file, name)
			}
		}
	}
}

// Scripts look up elements by id as soon as they load, so a missing one breaks the page.
func TestIDsInPage(t *testing.T) {
	page, err := frontend.ReadFile("frontend/index.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"icons.js", "texts.js", "app.js", "player.js", "map.js", "mix.js", "projects.js", "matches.js"} {
		if !strings.Contains(string(page), `<script src="`+file+`"></script>`) {
			t.Errorf("the page does not load %s", file)
		}
		script, err := frontend.ReadFile("frontend/" + file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`\$\("([\w-]+)"\)`).FindAllStringSubmatch(string(script), -1) {
			if !strings.Contains(string(page), `id="`+m[1]+`"`) {
				t.Errorf("%s uses the missing element %q", file, m[1])
			}
		}
	}
}
