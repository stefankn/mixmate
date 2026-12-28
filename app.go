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
	"github.com/stefankn/mixmate/internal/library"
	"github.com/stefankn/mixmate/internal/store"
)

// App is what the interface can call: its exported methods. It knows nothing
// about windows, so it can be tested without one.
type App struct {
	reveal   func(path string) error            // shows a file in Finder or Explorer
	emit     func()                             // tells the interface to ask for State
	pick     func(title string) (string, error) // shows the folder dialog; empty if cancelled
	analyzer func() (library.Analyzer, error)
	about    About

	store *store.Store

	control sync.Mutex // held while starting or stopping an analysis
	stop    context.CancelFunc
	stopped chan struct{} // closed when the analysis has ended

	mu          sync.Mutex // guards the fields below
	language    string
	folder      string
	busy        bool
	done        int
	total       int
	halted      bool
	problem     Problem
	tracks      map[string]store.Track // as measured
	corrections map[string]store.Correction
	failures    map[string]Failure
	shelf       *shelf // built from tracks when needed

	mapping sync.Mutex // guards the fields below
	mapped  string     // the files that places was made for
	places  []Place
}

// Problem is something the user should know. Code is the name of a text in
// frontend/texts.js; empty if there is no problem. Details are technical and
// hidden until asked for.
type Problem struct {
	Code    string `json:"code"`
	Details string `json:"details"`
}

// Failure is a file that was skipped. Reason is the name of a text too.
type Failure struct {
	Name    string `json:"name"`
	Reason  string `json:"reason"`
	Details string `json:"details"`
}

// About is what the About window shows.
type About struct {
	Version  string `json:"version"`  // empty if this is not a release
	Licenses string `json:"licenses"` // empty if this is not a package
}

// State is everything the interface shows.
type State struct {
	Language string    `json:"language"`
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

// folderTitles are the languages of the app, with the title of the folder dialog:
// the only text that the page doesn't show itself.
var folderTitles = map[string]string{
	"nl": "Kies je muziekmap",
	"en": "Choose your music folder",
}

const defaultLanguage = "en"

func (a *App) open(database string) {
	s, err := store.Open(database)
	if err != nil {
		a.report("library-open", err)
		return
	}
	a.store = s
	folder, err := s.Setting("folder")
	language, err2 := s.Setting("language")
	corrections, err3 := s.Corrections()
	if err := errors.Join(err, err2, err3); err != nil {
		a.report("library-read", err)
		return
	}
	a.mu.Lock()
	a.corrections = corrections
	if folderTitles[language] != "" {
		a.language = language
	}
	a.mu.Unlock()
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
	folder, err := a.pick(folderTitles[a.currentLanguage()])
	if err != nil {
		a.report("folder-dialog", err)
		return
	}
	if folder == "" || a.store == nil {
		return
	}
	if err := a.store.SetSetting("folder", folder); err != nil {
		a.report("folder-save", err)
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

func (a *App) currentLanguage() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.language == "" {
		return defaultLanguage
	}
	return a.language
}

// SetLanguage changes the language and remembers it.
func (a *App) SetLanguage(language string) error {
	if folderTitles[language] == "" {
		return errors.New("unknown language")
	}
	a.mu.Lock()
	a.language = language
	a.mu.Unlock()
	if a.store == nil {
		return nil
	}
	return a.store.SetSetting("language", language)
}

// About returns the version and the licences.
func (a *App) About() About { return a.about }

// State returns what to show now.
func (a *App) State() State {
	language := a.currentLanguage()
	a.mu.Lock()
	defer a.mu.Unlock()
	s := State{Language: language, Folder: a.folder, Busy: a.busy, Done: a.done, Total: a.total, Halted: a.halted,
		Problem: a.problem, Failures: []Failure{}}
	if a.folder != "" {
		s.Name = filepath.Base(a.folder)
	}
	for _, f := range a.failures {
		s.Failures = append(s.Failures, f)
	}
	sort.Slice(s.Failures, func(i, j int) bool { return s.Failures[i].Name < s.Failures[j].Name })

	s.Tracks = a.shelved().rows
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
		a.tracks, a.shelf = nil, nil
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
		code := "folder-closed"
		if errors.Is(err, fs.ErrNotExist) {
			code = "folder-missing"
		}
		return Problem{code, err.Error()}
	}
	stored, err := a.store.Tracks(embed.ModelName)
	if err != nil {
		return Problem{"library-read", err.Error()}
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
		return Problem{"library-read", err.Error()}
	}
	a.mu.Lock()
	a.tracks, a.failures, a.total, a.shelf = tracks, failures, len(todo), nil
	a.mu.Unlock()
	a.emit()

	if len(files) == 0 {
		return Problem{Code: "no-music"}
	}
	if len(todo) == 0 || ctx.Err() != nil {
		return Problem{}
	}
	analyze, err := a.analyzer()
	if err != nil {
		return Problem{"app-incomplete", err.Error()}
	}
	err = library.Update(ctx, a.store, todo, analyze, func(t store.Track, done, total int, err error) {
		a.mu.Lock()
		if err != nil {
			a.failures[t.Path] = failure(t.Path, err)
		} else {
			a.tracks[t.Path] = t
			a.shelf = nil
		}
		a.done, a.total = done, total
		a.mu.Unlock()
		a.emit()
	})
	if err != nil && !errors.Is(err, context.Canceled) {
		return Problem{"results-save", err.Error()}
	}
	return Problem{}
}

func (a *App) report(code string, err error) {
	a.mu.Lock()
	a.problem = Problem{code, err.Error()}
	a.mu.Unlock()
	a.emit()
}

func failure(path string, err error) Failure {
	reason := "file-damaged"
	var unopened *fs.PathError
	switch {
	case errors.As(err, &unopened):
		reason = "file-closed"
	case strings.Contains(err.Error(), embed.ErrTooShort.Error()):
		reason = "file-short"
	}
	return Failure{Name: filepath.Base(path), Reason: reason, Details: err.Error()}
}
