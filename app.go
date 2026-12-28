package main

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/stefankn/mixmate/internal/embed"
	"github.com/stefankn/mixmate/internal/features"
	"github.com/stefankn/mixmate/internal/library"
	"github.com/stefankn/mixmate/internal/store"
)

// App is what the interface can call: its exported methods. It knows nothing
// about windows, so it can be tested without one.
type App struct {
	emit     func()                 // tells the interface to ask for State
	pick     func() (string, error) // shows the folder dialog; empty if cancelled
	analyzer func() (library.Analyzer, error)

	store *store.Store

	control sync.Mutex // held while starting or stopping an analysis
	stop    context.CancelFunc
	stopped chan struct{} // closed when the analysis has ended

	mu       sync.Mutex // guards the fields below
	folder   string
	busy     bool
	done     int
	total    int
	halted   bool
	problem  Problem
	tracks   map[string]store.Track
	failures map[string]Failure
}

// Problem is something the user should know. Details are technical and hidden
// until asked for.
type Problem struct {
	Message string `json:"message"`
	Details string `json:"details"`
}

// Failure is a file that was skipped.
type Failure struct {
	Name    string `json:"name"`
	Reason  string `json:"reason"`
	Details string `json:"details"`
}

// Row is a track in the library list.
type Row struct {
	Path     string  `json:"path"`
	Artist   string  `json:"artist"`
	Title    string  `json:"title"`
	Duration float64 `json:"duration"` // seconds
	Tempo    float64 `json:"tempo"`    // BPM; 0 if unknown
	Key      string  `json:"key"`
	Camelot  string  `json:"camelot"`
	KeySure  bool    `json:"keySure"`
	Energy   float64 `json:"energy"` // 0 to 1 within this library
}

// State is everything the interface shows.
type State struct {
	Folder   string    `json:"folder"`
	Name     string    `json:"name"` // of the folder
	Busy     bool      `json:"busy"`
	Done     int       `json:"done"`
	Total    int       `json:"total"` // 0 while still looking for music
	Halted   bool      `json:"halted"`
	Problem  Problem   `json:"problem"`
	Failures []Failure `json:"failures"`
	Tracks   []Row     `json:"tracks"`
}

// sureKey is the confidence from which a key is shown without a question mark.
const sureKey = 0.2

func (a *App) open(database string) {
	s, err := store.Open(database)
	if err != nil {
		a.report("Mixmate can't open its library. Restart the app, or restart your computer if that doesn't help.", err)
		return
	}
	a.store = s
	folder, err := s.Setting("folder")
	if err != nil {
		a.report("Mixmate can't read its library.", err)
		return
	}
	if folder != "" {
		a.start(folder)
	}
}

func (a *App) close() {
	a.control.Lock()
	defer a.control.Unlock()
	a.halt()
	if a.store != nil {
		a.store.Close()
	}
}

// ChooseFolder asks for a music folder and analyses it.
func (a *App) ChooseFolder() {
	folder, err := a.pick()
	if err != nil {
		a.report("The folder window could not be opened. Please try again.", err)
		return
	}
	if folder == "" || a.store == nil {
		return
	}
	if err := a.store.SetSetting("folder", folder); err != nil {
		a.report("Mixmate can't save your choice of folder.", err)
		return
	}
	a.start(folder)
}

// Scan looks for new and changed files again, or continues after Cancel.
func (a *App) Scan() {
	a.mu.Lock()
	folder := a.folder
	a.mu.Unlock()
	if folder != "" && a.store != nil {
		a.start(folder)
	}
}

// Cancel stops the analysis after the tracks that are being worked on. What is
// finished is kept.
func (a *App) Cancel() {
	a.control.Lock()
	defer a.control.Unlock()
	a.halt()
}

// State returns what to show now.
func (a *App) State() State {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := State{Folder: a.folder, Busy: a.busy, Done: a.done, Total: a.total, Halted: a.halted,
		Problem: a.problem, Failures: []Failure{}, Tracks: []Row{}}
	if a.folder != "" {
		s.Name = filepath.Base(a.folder)
	}
	for _, f := range a.failures {
		s.Failures = append(s.Failures, f)
	}
	sort.Slice(s.Failures, func(i, j int) bool { return s.Failures[i].Name < s.Failures[j].Name })

	paths := make([]string, 0, len(a.tracks))
	for p := range a.tracks {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	summaries := make([]features.Summary, len(paths))
	for i, p := range paths {
		summaries[i] = a.tracks[p].Whole.Summary
	}
	energy := features.Energy(summaries)
	for i, p := range paths {
		t := a.tracks[p]
		artist, title := library.Names(t)
		s.Tracks = append(s.Tracks, Row{
			Path: p, Artist: artist, Title: title, Duration: t.Duration,
			Tempo: t.Whole.Tempo, Key: t.Whole.Key.String(), Camelot: t.Whole.Key.Camelot(),
			KeySure: t.Whole.KeyConfidence >= sureKey, Energy: energy[i],
		})
	}
	return s
}

// halt stops a running analysis and waits for it. The caller holds control.
func (a *App) halt() {
	if a.stop != nil {
		a.stop()
		<-a.stopped
		a.stop = nil
	}
}

func (a *App) start(folder string) {
	a.control.Lock()
	defer a.control.Unlock()
	a.halt()

	a.mu.Lock()
	if folder != a.folder {
		a.tracks = nil
	}
	a.folder, a.busy, a.halted, a.done, a.total = folder, true, false, 0, 0
	a.problem, a.failures = Problem{}, map[string]Failure{}
	a.mu.Unlock()
	a.emit()

	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	a.stop, a.stopped = cancel, stopped
	go func() {
		defer close(stopped)
		defer cancel()
		problem := a.run(ctx, folder)
		a.mu.Lock()
		a.busy = false
		a.halted = ctx.Err() != nil
		a.problem = problem
		a.mu.Unlock()
		a.emit()
	}()
}

func (a *App) run(ctx context.Context, folder string) Problem {
	files, err := library.Files(folder)
	if err != nil {
		message := "Mixmate can't open this folder. Check that it still exists and that Mixmate may read it."
		if errors.Is(err, fs.ErrNotExist) {
			message = "This folder can't be found. If it's on an external drive, connect it and try again."
		}
		return Problem{message, err.Error()}
	}
	stored, err := a.store.Tracks(embed.ModelName)
	if err != nil {
		return Problem{"Mixmate can't read its library.", err.Error()}
	}
	present := map[store.File]bool{}
	for _, f := range files {
		present[f] = true
	}
	tracks := map[string]store.Track{}
	failures := map[string]Failure{}
	for _, t := range stored {
		if !present[t.File] || t.Version != library.AnalysisVersion {
			continue
		}
		if t.Error != "" {
			failures[t.Path] = failure(t.Path, errors.New(t.Error))
		} else {
			tracks[t.Path] = t
		}
	}
	todo, err := library.Pending(a.store, files)
	if err != nil {
		return Problem{"Mixmate can't read its library.", err.Error()}
	}
	a.mu.Lock()
	a.tracks, a.failures, a.total = tracks, failures, len(todo)
	a.mu.Unlock()
	a.emit()

	if len(files) == 0 {
		return Problem{Message: "There is no music in this folder. Mixmate can use MP3, WAV and FLAC files."}
	}
	if len(todo) == 0 || ctx.Err() != nil {
		return Problem{}
	}
	analyze, err := a.analyzer()
	if err != nil {
		return Problem{"A part of Mixmate is missing, so it can't analyse music. Install the app again.", err.Error()}
	}
	err = library.Update(ctx, a.store, todo, analyze, func(t store.Track, done, total int, err error) {
		a.mu.Lock()
		if err != nil {
			a.failures[t.Path] = failure(t.Path, err)
		} else {
			a.tracks[t.Path] = t
		}
		a.done, a.total = done, total
		a.mu.Unlock()
		a.emit()
	})
	if err != nil && !errors.Is(err, context.Canceled) {
		return Problem{"Mixmate can't save its results. Check that your disk isn't full.", err.Error()}
	}
	return Problem{}
}

func (a *App) report(message string, err error) {
	a.mu.Lock()
	a.problem = Problem{message, err.Error()}
	a.mu.Unlock()
	a.emit()
}

func failure(path string, err error) Failure {
	reason := "The file is damaged or not a real music file."
	var unopened *fs.PathError
	switch {
	case errors.As(err, &unopened):
		reason = "The file could not be opened."
	case strings.Contains(err.Error(), embed.ErrTooShort.Error()):
		reason = "The track is too short."
	}
	return Failure{Name: filepath.Base(path), Reason: reason, Details: err.Error()}
}
