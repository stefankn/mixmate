package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"sort"
	"strings"

	"github.com/stefankn/mixmate/internal/embed"
	"github.com/stefankn/mixmate/internal/features"
	"github.com/stefankn/mixmate/internal/layout"
	"github.com/stefankn/mixmate/internal/library"
	"github.com/stefankn/mixmate/internal/match"
	"github.com/stefankn/mixmate/internal/store"
)

// Row is a track as the interface shows it.
type Row struct {
	Path      string  `json:"path"`
	Artist    string  `json:"artist"`
	Title     string  `json:"title"`
	Duration  float64 `json:"duration"` // seconds
	Tempo     float64 `json:"tempo"`    // BPM; 0 if unknown
	Key       string  `json:"key"`
	Camelot   string  `json:"camelot"`
	KeySure   bool    `json:"keySure"`
	Energy    float64 `json:"energy"`    // 0 to 1 within this library
	Highlight float64 `json:"highlight"` // seconds; where a preview starts

	Intro Edge `json:"intro"` // starts quietly and builds up
	Outro Edge `json:"outro"` // winds down before the end

	// What Mixmate measured, which differs from the above after a correction.
	MeasuredTempo   float64 `json:"measuredTempo"`
	MeasuredKey     string  `json:"measuredKey"`
	MeasuredKeySure bool    `json:"measuredKeySure"`
	TempoCorrected  bool    `json:"tempoCorrected"`
	KeyCorrected    bool    `json:"keyCorrected"`
}

// Edge is features.Edge for the interface. Seconds is 0 if there is none.
type Edge struct {
	Seconds float64 `json:"seconds"`
	Quieter float64 `json:"quieter"`
	Beat    float64 `json:"beat"`
}

// MatchRow is one suggestion. Scores run from 0 to 1. The tempo goes From one To
// the other, a change of Stretch (0.05 is 5%). To is the tempo of the track times
// Factor. From or To is 0 if the tempo is unknown.
type MatchRow struct {
	Track   Row     `json:"track"`
	Score   float64 `json:"score"`
	Sound   float64 `json:"sound"`
	Key     float64 `json:"key"`
	Tempo   float64 `json:"tempo"`
	Energy  float64 `json:"energy"`
	From    float64 `json:"from"`
	To      float64 `json:"to"`
	Factor  float64 `json:"factor"`
	Stretch float64 `json:"stretch"`
	Blends  bool    `json:"blends"`
	Shift   int     `json:"shift"`
	Rating  int     `json:"rating"`
}

// MatchList holds the suggestions for one track. Track is empty if the track is
// no longer in the library.
type MatchList struct {
	Track   Row        `json:"track"`
	Vocals  []Part     `json:"vocals"` // covers the track; empty if not analysed yet
	Matches []MatchRow `json:"matches"`
}

// Part is features.VocalSpan for the interface. Level is 0 without vocals, 1 if
// that is unsure and 2 with vocals.
type Part struct {
	Start float64 `json:"start"` // seconds
	End   float64 `json:"end"`
	Level int     `json:"level"`
}

// Options are the user's choices for matching.
type Options struct {
	Sound     float64 `json:"sound"`
	Key       float64 `json:"key"`
	Tempo     float64 `json:"tempo"`
	Energy    float64 `json:"energy"`
	BlendOnly bool    `json:"blendOnly"` // leave out tempo changes
	HideHelp  bool    `json:"hideHelp"`  // the explanation of the sliders is collapsed
}

const (
	// sureKey is the confidence from which a key is shown without a question
	// mark.
	sureKey = 0.2
	// mostMatches keeps the list readable in a large library.
	mostMatches = 100
	// The tempos that a correction may have, in BPM.
	lowestTempo, highestTempo = 30, 300
)

var errNotInLibrary = errors.New("this track is not in the library")

// shelf is the library prepared for showing and matching. It never changes; a
// changed library gets a new one.
type shelf struct {
	rows  []Row
	items []match.Item
	index map[string]int // by path
	files string         // identifies the files and their versions
}

// shelved returns the current shelf. The caller holds mu.
func (a *App) shelved() *shelf {
	if a.shelf != nil {
		return a.shelf
	}
	s := &shelf{rows: []Row{}, index: map[string]int{}}
	paths := make([]string, 0, len(a.tracks))
	for p := range a.tracks {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	tracks := make([]store.Track, len(paths))
	summaries := make([]features.Summary, len(paths))
	for i, p := range paths {
		tracks[i] = a.tracks[p]
		summaries[i] = tracks[i].Whole.Summary
	}
	energy, songs := features.Energy(summaries), library.Songs(tracks)
	for i, t := range tracks {
		artist, title := library.Names(t)
		s.index[t.Path] = i
		s.files += fmt.Sprintln(t.File)
		used, c := t.Whole.Summary, a.corrections[t.Path]
		if c.Tempo != 0 {
			used.Tempo, used.TempoConfidence = c.Tempo, 1
		}
		if c.Key != nil {
			used.Key, used.KeyConfidence = *c.Key, 1
		}
		s.items = append(s.items, match.Item{Summary: used, Embedding: t.Whole.Embedding, Song: songs[i]})
		s.rows = append(s.rows, Row{
			Path: t.Path, Artist: artist, Title: title, Duration: t.Duration,
			Tempo: used.Tempo, Key: used.Key.String(), Camelot: used.Key.Camelot(),
			KeySure: used.KeyConfidence >= sureKey, Energy: energy[i], Highlight: highlight(t),
			Intro: Edge(t.Curve.Intro()), Outro: Edge(t.Curve.Outro()),
			MeasuredTempo: t.Whole.Tempo, MeasuredKey: t.Whole.Key.String(), MeasuredKeySure: t.Whole.KeyConfidence >= sureKey,
			TempoCorrected: c.Tempo != 0, KeyCorrected: c.Key != nil,
		})
	}
	a.shelf = s
	return s
}

// highlight is the start of the loudest section, usually a chorus or drop.
func highlight(t store.Track) float64 {
	if len(t.Sections) == 0 {
		return 0
	}
	best := t.Sections[0]
	for _, s := range t.Sections {
		if s.Loudness > best.Loudness {
			best = s
		}
	}
	return best.Start
}

func (a *App) current() *shelf {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.shelved()
}

// Matches returns the best tracks to play after the one at path.
func (a *App) Matches(path string) MatchList {
	list := MatchList{Vocals: []Part{}, Matches: []MatchRow{}}
	s := a.current()
	query, ok := s.index[path]
	if !ok {
		return list
	}
	list.Track = s.rows[query]
	a.mu.Lock()
	track := a.tracks[path]
	a.mu.Unlock()
	for _, v := range features.VocalSpans(track.Vocals, embed.PatchSeconds, track.Duration) {
		list.Vocals = append(list.Vocals, Part{v.Start, v.End, int(v.Level)})
	}
	ratings, err := a.store.Ratings(path)
	if err != nil {
		a.report("ratings-read", err)
	}
	o := a.Options()
	for _, m := range match.Rank(s.items, query, o.weights()) {
		if o.BlendOnly && !m.Blends() {
			continue
		}
		row := s.matchRow(m)
		row.Rating = ratings[row.Track.Path]
		list.Matches = append(list.Matches, row)
		if len(list.Matches) == mostMatches {
			break
		}
	}
	return list
}

func (s *shelf) matchRow(m match.Match) MatchRow {
	from, to, factor := m.Tempos()
	return MatchRow{
		Track: s.rows[m.Index], Score: m.Score, Sound: m.Sound, Key: m.Key, Tempo: m.Tempo, Energy: m.Energy,
		From: from, To: to, Factor: factor, Stretch: m.Stretch, Blends: m.Blends(), Shift: m.Shift,
	}
}

func (o Options) weights() match.Weights {
	return match.Weights{Sound: o.Sound, Key: o.Key, Tempo: o.Tempo, Energy: o.Energy}
}

// Place is where a track is on the map, from 0 to 1 on both axes.
type Place struct {
	Path string  `json:"path"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

// Map places the tracks so that those that sound alike are close together. It
// can take seconds for thousands of tracks, so the result is kept until the
// files change.
func (a *App) Map() []Place {
	a.mapping.Lock()
	defer a.mapping.Unlock()
	s := a.current()
	if a.places != nil && a.mapped == s.files {
		return a.places
	}
	embeddings := make([][]float32, len(s.items))
	for i, it := range s.items {
		embeddings[i] = it.Embedding
	}
	places := []Place{}
	for i, p := range layout.Map(embeddings) {
		places = append(places, Place{s.rows[i].Path, p.X, p.Y})
	}
	a.mapped, a.places = s.files, places
	return places
}

// DefaultOptions returns the options of a new installation.
func (a *App) DefaultOptions() Options {
	w := match.DefaultWeights
	return Options{Sound: w.Sound, Key: w.Key, Tempo: w.Tempo, Energy: w.Energy}
}

// Options returns the saved options.
func (a *App) Options() Options {
	o := a.DefaultOptions()
	if a.store == nil {
		return o
	}
	saved, err := a.store.Setting("matching")
	if err != nil || saved == "" || json.Unmarshal([]byte(saved), &o) != nil {
		return a.DefaultOptions()
	}
	return o
}

// SetOptions saves the options.
func (a *App) SetOptions(o Options) error {
	for _, w := range []float64{o.Sound, o.Key, o.Tempo, o.Energy} {
		if !(w >= 0 && w <= 1) {
			return errors.New("a weight must be from 0 to 1")
		}
	}
	data, err := json.Marshal(o)
	if err != nil {
		return err
	}
	return a.store.SetSetting("matching", string(data))
}

// Rate saves a thumbs up (1) or down (-1) for playing second after first. 0
// removes it.
func (a *App) Rate(first, second string, value int) error {
	if value < -1 || value > 1 {
		return errors.New("a rating must be -1, 0 or 1")
	}
	return a.store.Rate(first, second, value)
}

// Correct replaces the measured tempo and key of a track. A tempo of 0 or an
// empty key goes back to the measured value.
func (a *App) Correct(path string, tempo float64, key string) error {
	if _, ok := a.current().index[path]; !ok {
		return errNotInLibrary
	}
	if tempo != 0 && !(tempo >= lowestTempo && tempo <= highestTempo) {
		return errors.New("the tempo is out of range")
	}
	c := store.Correction{Tempo: tempo}
	if key != "" {
		k, err := features.ParseKey(key)
		if err != nil {
			return err
		}
		c.Key = &k
	}
	if err := a.store.Correct(path, c); err != nil {
		return err
	}
	a.mu.Lock()
	a.corrections[path] = c
	a.shelf = nil
	a.mu.Unlock()
	a.emit()
	return nil
}

// Reveal shows a track in Finder or Explorer.
func (a *App) Reveal(path string) error {
	if _, ok := a.current().index[path]; !ok {
		return errNotInLibrary
	}
	return a.reveal(path)
}

// serveAudio sends a track to the player. It only serves files in the library.
func (a *App) serveAudio(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	if _, ok := a.current().index[path]; !ok || r.URL.Path != "/audio" {
		http.NotFound(w, r)
		return
	}
	kind := map[string]string{".mp3": "audio/mpeg", ".wav": "audio/wav", ".flac": "audio/flac"}
	w.Header().Set("Content-Type", kind[strings.ToLower(filepath.Ext(path))])
	http.ServeFile(w, r, path)
}
