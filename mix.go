package main

import (
	"encoding/json"
	"errors"
	"math"
	"slices"

	"github.com/stefankn/mixmate/internal/library"
	"github.com/stefankn/mixmate/internal/match"
	"github.com/stefankn/mixmate/internal/plan"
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

// Mix returns the saved mix, without tracks that are no longer in the library.
func (a *App) Mix() Mix {
	return a.describeMix(a.savedMix(), a.current())
}

// MakeMix plans a mix around the locked tracks of the one before. Asking again
// with the same options gives a different mix.
func (a *App) MakeMix(o MixOptions) (Mix, error) {
	if !(o.Minutes >= leastMinutes && o.Minutes <= mostMinutes) || !(o.Part >= leastPart && o.Part <= mostPart) {
		return Mix{}, errMixOptions
	}
	s, old := a.current(), a.savedMix()
	next := savedMix{Options: o, Removed: old.Removed}
	if o == old.Options && len(old.Tracks) > 0 {
		next.Variation = old.Variation + 1
	}

	options, tracks := a.planOptions(s, o), a.planTracks(s, old.Removed)
	options.Variation = next.Variation
	before := a.describeMix(old, s)
	locked := map[string]bool{}
	for n, step := range before.Steps {
		if step.Locked {
			path := step.Match.Track.Path
			locked[path] = true
			options.Fixed = append(options.Fixed, plan.Fixed{
				Index: s.index[path], At: step.Start / before.Length, Last: n > 0 && n == len(before.Steps)-1,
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
	return a.keepMix(next, s)
}

// ChangeMix saves the mix as the user arranged it: the tracks in their new order
// and those taken out.
func (a *App) ChangeMix(tracks []MixTrack, removed []string) (Mix, error) {
	s, m := a.current(), a.savedMix()
	songs := map[int]bool{}
	for _, t := range tracks {
		i, ok := s.index[t.Path]
		if !ok || songs[s.items[i].Song] {
			return Mix{}, errMixTracks
		}
		songs[s.items[i].Song] = true
	}
	m.Tracks, m.Removed = tracks, removed
	return a.keepMix(m, s)
}

// MixChoices returns the tracks that could replace the one at path in the mix,
// best first.
func (a *App) MixChoices(path string) []MixChoice {
	s, m, out := a.current(), a.savedMix(), []MixChoice{}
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

func (a *App) savedMix() savedMix {
	m := savedMix{Options: defaultMix}
	if a.store == nil {
		return m
	}
	saved, err := a.store.Setting("mix")
	if err != nil || saved == "" || json.Unmarshal([]byte(saved), &m) != nil {
		return savedMix{Options: defaultMix}
	}
	return m
}

func (a *App) keepMix(m savedMix, s *shelf) (Mix, error) {
	data, err := json.Marshal(m)
	if err != nil {
		return Mix{}, err
	}
	if a.store == nil || a.store.SetSetting("mix", string(data)) != nil {
		return Mix{}, errMixSave
	}
	return a.describeMix(m, s), nil
}

func (a *App) describeMix(m savedMix, s *shelf) Mix {
	out := Mix{Options: m.Options, Steps: []MixStep{}, Short: m.Short, Removed: []string{}}
	for _, path := range m.Removed {
		if _, ok := s.index[path]; ok {
			out.Removed = append(out.Removed, path)
		}
	}
	var tracks []int
	var locked []bool
	for _, t := range m.Tracks {
		if i, ok := s.index[t.Path]; ok {
			tracks, locked = append(tracks, i), append(locked, t.Locked)
		}
	}
	if len(tracks) == 0 {
		return out
	}
	p := plan.Arrange(a.planTracks(s, nil), tracks, a.planOptions(s, m.Options))
	out.Length = p.Length
	for n, step := range p.Steps {
		row := MatchRow{Track: s.rows[step.Index]}
		if n > 0 {
			row = s.matchRow(step.Match)
		}
		out.Steps = append(out.Steps, MixStep{Match: row, Locked: locked[n], Start: step.Start,
			Played: math.Max(step.Played, 0), Drive: step.Drive})
	}
	return out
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
