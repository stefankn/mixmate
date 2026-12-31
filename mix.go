package main

import (
	"encoding/json"
	"errors"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stefankn/mixmate/internal/library"
	"github.com/stefankn/mixmate/internal/match"
	"github.com/stefankn/mixmate/internal/plan"
	"github.com/stefankn/mixmate/internal/store"
)

// MixOptions are the user's choices for planning a mix.
type MixOptions struct {
	Minutes float64 `json:"minutes"`
	Megamix bool    `json:"megamix"` // play a part of each song
	Part    float64 `json:"part"`    // seconds per song in a megamix
}

// MixTrack is a track in a planned mix. A new plan keeps the locked ones.
type MixTrack struct {
	Path   string `json:"path"`
	Locked bool   `json:"locked"`
}

// Mix is a planned mix as the interface shows it.
type Mix struct {
	Options MixOptions `json:"options"`
	Steps   []MixStep  `json:"steps"`
	Length  float64    `json:"length"` // seconds
	Short   bool       `json:"short"`  // too few songs for the length asked for
	// Removed are the tracks that the user took out. New plans leave them out.
	Removed []string `json:"removed"`
}

// MixStep is one track in a mix. Match is the transition from the track before;
// for the first it only has the track.
type MixStep struct {
	// Missing means that the track is not in the library now, for example because
	// its drive is not connected. Then only its names and Locked are known.
	Missing bool `json:"missing"`

	Match  MatchRow `json:"match"`
	Locked bool     `json:"locked"`
	Start  float64  `json:"start"`  // seconds from the start of the mix
	Played float64  `json:"played"` // seconds
	Drive  float64  `json:"drive"`  // energy and tempo, from 0 to 1
}

// MixChoice is a track that could replace another in a mix. Before and After are
// the scores with its neighbours, 0 if there is none.
type MixChoice struct {
	Path   string  `json:"path"`
	Before float64 `json:"before"`
	After  float64 `json:"after"`
}

// savedMix is what the database keeps of a mix.
type savedMix struct {
	Options   MixOptions
	Variation uint64
	Tracks    []MixTrack
	Removed   []string
	Short     bool
}

const (
	leastMinutes, mostMinutes = 5, 600
	leastPart, mostPart       = 40, 600
)

var defaultMix = MixOptions{Minutes: 60, Part: plan.MegamixPart}

// Errors for the interface are names of texts in frontend/texts.js.
var (
	errMixOptions = errors.New("mix-options")
	errMixShort   = errors.New("mix-short")
	errMixTracks  = errors.New("mix-tracks")
	errMixSave    = errors.New("mix-save")
)

// Mix returns the saved mix. Tracks that are not in the library now are marked.
func (a *App) Mix() Mix {
	s, project := a.opened()
	return a.describeMix(a.savedMix(project), s)
}

// MakeMix plans a mix around the locked tracks of the one before. Asking again
// with the same options gives a different mix.
func (a *App) MakeMix(o MixOptions) (Mix, error) {
	if !(o.Minutes >= leastMinutes && o.Minutes <= mostMinutes) || !(o.Part >= leastPart && o.Part <= mostPart) {
		return Mix{}, errMixOptions
	}
	s, project := a.opened()
	old := a.savedMix(project)
	next := savedMix{Options: o, Removed: old.Removed}
	if o == old.Options && len(old.Tracks) > 0 {
		next.Variation = old.Variation + 1
	}

	options, tracks := a.planOptions(s, o), a.planTracks(s, old.Removed)
	options.Variation = next.Variation
	before := a.describeMix(old, s)
	locked := map[string]bool{}
	missing := map[int]MixTrack{} // locked, by position
	last := -1
	for n, step := range before.Steps {
		if !step.Missing {
			last = n
		} else if step.Locked {
			missing[n] = MixTrack{step.Match.Track.Path, true}
		}
	}
	for n, step := range before.Steps {
		if step.Locked && !step.Missing {
			path := step.Match.Track.Path
			locked[path] = true
			options.Fixed = append(options.Fixed, plan.Fixed{
				Index: s.index[path], At: step.Start / before.Length, Last: n > 0 && n == last,
			})
		}
	}
	p, err := plan.Make(tracks, options)
	if errors.Is(err, plan.ErrTooShort) {
		return Mix{}, errMixShort
	}
	if err != nil {
		return Mix{}, err
	}
	next.Short = p.Short
	for _, step := range p.Steps {
		path := s.rows[step.Index].Path
		next.Tracks = append(next.Tracks, MixTrack{path, locked[path]})
	}
	// Locked tracks that are missing keep their place for when they are back.
	for _, n := range slices.Sorted(maps.Keys(missing)) {
		next.Tracks = slices.Insert(next.Tracks, min(n, len(next.Tracks)), missing[n])
	}
	return a.keepMix(next, s, project)
}

// ChangeMix saves the mix as the user arranged it: the tracks in their new order
// and those taken out. New tracks must be in the library, and be another song than
// the rest. Tracks that were in the mix already may stay, even if they are missing
// or another version of a song came back.
func (a *App) ChangeMix(tracks []MixTrack, removed []string) (Mix, error) {
	s, project := a.opened()
	m := a.savedMix(project)
	old, seen, songs := map[string]bool{}, map[string]bool{}, map[int]string{}
	for _, t := range m.Tracks {
		old[t.Path] = true
	}
	for _, t := range tracks {
		i, ok := s.index[t.Path]
		if seen[t.Path] || !ok && !old[t.Path] {
			return Mix{}, errMixTracks
		}
		seen[t.Path] = true
		if !ok {
			continue
		}
		song := s.items[i].Song
		if other, twice := songs[song]; twice && !(old[t.Path] && old[other]) {
			return Mix{}, errMixTracks
		}
		songs[song] = t.Path
	}
	// The interface doesn't know about removed tracks that are missing.
	for _, path := range m.Removed {
		if _, ok := s.index[path]; !ok && !slices.Contains(removed, path) {
			removed = append(removed, path)
		}
	}
	m.Tracks, m.Removed = tracks, removed
	return a.keepMix(m, s, project)
}

// MixChoices returns the tracks that could replace the one at path in the mix,
// best first.
func (a *App) MixChoices(path string) []MixChoice {
	s, project := a.opened()
	m, out := a.savedMix(project), []MixChoice{}
	var tracks []int
	for _, t := range m.Tracks {
		if i, ok := s.index[t.Path]; ok {
			tracks = append(tracks, i)
		}
	}
	at := slices.Index(tracks, s.index[path])
	if _, ok := s.index[path]; !ok || at < 0 {
		return out
	}
	// The user may want a removed track back here.
	for _, c := range plan.Choices(a.planTracks(s, nil), tracks, at, a.planOptions(s, m.Options)) {
		out = append(out, MixChoice{s.rows[c.Index].Path, c.Before, c.After})
	}
	return out
}

// opened returns the shelf and the id of the open project. Together, so that a mix
// ends up in its own project if the user opens another one in the meantime.
func (a *App) opened() (*shelf, int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.shelved(), a.project
}

func (a *App) savedMix(project int64) savedMix {
	m := savedMix{Options: defaultMix}
	if a.store == nil || project == 0 {
		return m
	}
	saved, err := a.store.Mix(project)
	if err != nil || saved == "" || json.Unmarshal([]byte(saved), &m) != nil {
		return savedMix{Options: defaultMix}
	}
	return m
}

func (a *App) keepMix(m savedMix, s *shelf, project int64) (Mix, error) {
	data, err := json.Marshal(m)
	if err != nil {
		return Mix{}, err
	}
	out := a.describeMix(m, s)
	if a.store == nil || a.store.SetMix(project, string(data), out.Length) != nil {
		return Mix{}, errMixSave
	}
	return out, nil
}

func (a *App) describeMix(m savedMix, s *shelf) Mix {
	out := Mix{Options: m.Options, Steps: []MixStep{}, Short: m.Short, Removed: []string{}}
	for _, path := range m.Removed {
		if _, ok := s.index[path]; ok {
			out.Removed = append(out.Removed, path)
		}
	}
	var tracks []int
	for _, t := range m.Tracks {
		if i, ok := s.index[t.Path]; ok {
			tracks = append(tracks, i)
		}
	}
	var p plan.Plan
	if len(tracks) > 0 {
		p = plan.Arrange(a.planTracks(s, nil), tracks, a.planOptions(s, m.Options))
	}
	out.Length = p.Length
	n := 0 // in the plan, which only has the tracks that are there
	for _, t := range m.Tracks {
		if _, ok := s.index[t.Path]; !ok {
			out.Steps = append(out.Steps, MixStep{Missing: true, Locked: t.Locked, Match: MatchRow{Track: a.missingRow(t.Path)}})
			continue
		}
		step := p.Steps[n]
		row := MatchRow{}
		if n > 0 {
			row = s.matchRow(step.Match)
		}
		row.Track = s.rows[step.Index]
		out.Steps = append(out.Steps, MixStep{Match: row, Locked: t.Locked, Start: step.Start,
			Played: math.Max(step.Played, 0), Drive: step.Drive})
		n++
	}
	return out
}

// missingRow names a track that is not in the library now, as far as the database
// still knows it.
func (a *App) missingRow(path string) Row {
	t := store.Track{File: store.File{Path: path}}
	if a.store != nil {
		var err error
		if t.Title, t.Artist, err = a.store.Names(path); err != nil {
			a.report("library-read", err)
		}
	}
	if t.Title == "" {
		t.Title = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	artist, title := library.Names(t)
	return Row{Path: path, Artist: artist, Title: title}
}

// planTracks returns the tracks of the shelf, in the same order. Those in removed
// and versions without vocals or music are not chosen.
func (a *App) planTracks(s *shelf, removed []string) []plan.Track {
	out := make([]plan.Track, len(s.rows))
	for i, r := range s.rows {
		out[i] = plan.Track{Item: s.items[i], Duration: r.Duration, Intro: r.Intro.Seconds > 0, Outro: r.Outro.Seconds > 0,
			Skip: library.Partial(r.Title) || slices.Contains(removed, r.Path)}
	}
	return out
}

func (a *App) planOptions(s *shelf, m MixOptions) plan.Options {
	o := plan.Options{Length: m.Minutes * 60, Overlap: plan.MixOverlap, Weights: match.DefaultWeights, Ratings: map[[2]int]int{}}
	if m.Megamix {
		o.Part, o.Overlap = m.Part, plan.MegamixOverlap
	}
	if a.store == nil {
		return o
	}
	ratings, err := a.store.AllRatings()
	if err != nil {
		a.report("ratings-read", err)
	}
	for pair, value := range ratings {
		first, ok1 := s.index[pair[0]]
		second, ok2 := s.index[pair[1]]
		if ok1 && ok2 {
			o.Ratings[[2]int{first, second}] = value
		}
	}
	return o
}
