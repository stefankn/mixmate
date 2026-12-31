package main

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/stefankn/mixmate/internal/embed"
	"github.com/stefankn/mixmate/internal/library"
	"github.com/stefankn/mixmate/internal/store"
	"github.com/stefankn/mixmate/internal/update"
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

	mu          sync.Mutex     // guards the fields below
	update      update.Release // a newer version, empty if there is none
	language    string
	project     int64              // the open one, 0 if there is none
	name        string             // of the project
	folders     []string           // in the order they were added
	trouble     map[string]Problem // folders that give no music, by path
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

// Folder is a music folder in the library. All folders are used together.
type Folder struct {
	Path    string  `json:"path"`
	Name    string  `json:"name"`
	Tracks  int     `json:"tracks"`  // that are ready
	Problem Problem `json:"problem"` // why it gives no music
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
	Language string         `json:"language"`
	Project  int64          `json:"project"`  // the open one, 0 if there is none
	Name     string         `json:"name"`     // of the open project
	Projects []Project      `json:"projects"` // the one opened last first
	Folders  []Folder       `json:"folders"`
	Busy     bool           `json:"busy"`
	Done     int            `json:"done"`
	Total    int            `json:"total"` // 0 while still looking for music
	Halted   bool           `json:"halted"`
	Problem  Problem        `json:"problem"`
	Failures []Failure      `json:"failures"`
	Tracks   []Row          `json:"tracks"`
	Update   update.Release `json:"update"` // a newer version, empty if there is none
}

// folderTitles are the languages of the app, with the title of the folder dialog:
// the only text that the page doesn't show itself.
var folderTitles = map[string]string{
	"nl": "Kies een map met muziek",
	"en": "Choose a folder with music",
}

const defaultLanguage = "en"

func (a *App) open(database string) {
	s, err := store.Open(database)
	if err != nil {
		a.report("library-open", err)
		return
	}
	a.store = s
	projects, err := loadProjects(s)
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
	if len(projects) > 0 {
		a.control.Lock()
		defer a.control.Unlock()
		a.enter(projects[0])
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

// askFolder lets the user choose a folder. It reports false without one.
func (a *App) askFolder() (string, bool) {
	folder, err := a.pick(folderTitles[a.currentLanguage()])
	if err != nil {
		a.report("folder-dialog", err)
		return "", false
	}
	if folder == "" || a.store == nil {
		return "", false
	}
	return filepath.Clean(folder), true
}

// AddFolder asks for a music folder, adds it to the project and analyses it. Without
// an open project it makes one.
func (a *App) AddFolder() {
	folder, ok := a.askFolder()
	if !ok {
		return
	}
	a.control.Lock()
	defer a.control.Unlock()
	project := a.currentProject()
	if project == 0 {
		a.create(folder)
		return
	}
	folders := a.currentFolders()
	if !slices.Contains(folders, folder) {
		folders = append(folders, folder)
		if err := a.store.SetFolders(project, folders); err != nil {
			a.report("folder-save", err)
			return
		}
	}
	a.start(folders)
}

// RemoveFolder takes a folder out of the project. What is known about its tracks
// stays in the database, for when the folder is added again.
func (a *App) RemoveFolder(path string) {
	if a.store == nil {
		return
	}
	a.control.Lock()
	defer a.control.Unlock()
	folders := a.currentFolders()
	at := slices.Index(folders, path)
	if at < 0 {
		return
	}
	folders = slices.Delete(folders, at, at+1)
	if err := a.store.SetFolders(a.currentProject(), folders); err != nil {
		a.report("folder-save", err)
		return
	}
	a.mu.Lock()
	busy := a.busy
	a.mu.Unlock()
	a.halt()

	a.mu.Lock()
	a.folders = folders
	gone := func(path string) bool {
		return !slices.ContainsFunc(folders, func(f string) bool { return within(path, f) })
	}
	maps.DeleteFunc(a.tracks, func(path string, _ store.Track) bool { return gone(path) })
	maps.DeleteFunc(a.failures, func(path string, _ Failure) bool { return gone(path) })
	a.shelf = nil
	if len(folders) == 0 {
		a.busy, a.halted, a.problem = false, false, Problem{}
	}
	a.mu.Unlock()
	a.remember()
	a.emit()
	if busy && len(folders) > 0 { // go on with the other folders
		a.start(folders)
	}
}

// within reports whether the file at path is somewhere inside folder.
func within(path, folder string) bool {
	separator := string(filepath.Separator)
	return strings.HasPrefix(path, strings.TrimSuffix(folder, separator)+separator)
}

func (a *App) currentFolders() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.folders)
}

// Scan looks for new and changed files again, or continues after Cancel.
func (a *App) Scan() {
	a.control.Lock()
	defer a.control.Unlock()
	if folders := a.currentFolders(); len(folders) > 0 && a.store != nil {
		a.start(folders)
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
	var projects []store.Project
	var err error
	if a.store != nil {
		projects, err = a.store.Projects()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s := State{Language: language, Project: a.project, Name: a.name, Projects: []Project{}, Folders: []Folder{},
		Busy: a.busy, Done: a.done, Total: a.total, Halted: a.halted, Problem: a.problem, Failures: []Failure{}, Update: a.update}
	if err != nil && s.Problem.Code == "" {
		s.Problem = Problem{"library-read", err.Error()}
	}
	for _, p := range projects {
		s.Projects = append(s.Projects, describeProject(p))
	}
	for _, path := range a.folders {
		f := Folder{Path: path, Name: filepath.Base(path), Problem: a.trouble[path]}
		for p := range a.tracks {
			if within(p, path) {
				f.Tracks++
			}
		}
		s.Folders = append(s.Folders, f)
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

// start looks for music in the folders and analyses what is new. The caller holds
// control.
func (a *App) start(folders []string) {
	a.halt()

	a.mu.Lock()
	a.folders, a.busy, a.halted, a.done, a.total = folders, true, false, 0, 0
	a.problem, a.trouble, a.failures = Problem{}, map[string]Problem{}, map[string]Failure{}
	a.mu.Unlock()
	a.emit()

	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	a.stop, a.stopped = cancel, stopped
	go func() {
		defer close(stopped)
		defer cancel()
		problem := a.run(ctx, folders)
		a.mu.Lock()
		a.busy = false
		a.halted = ctx.Err() != nil
		a.problem = problem
		a.mu.Unlock()
		a.emit()
	}()
}

// findMusic lists the files in all folders. A folder inside another one counts
// once, and a folder that can't be read does not stop the others.
func findMusic(folders []string) ([]store.File, map[string]Problem) {
	var files []store.File
	trouble, seen := map[string]Problem{}, map[string]bool{}
	for _, folder := range folders {
		found, err := library.Files(folder)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			trouble[folder] = Problem{"folder-missing", err.Error()}
		case err != nil:
			trouble[folder] = Problem{"folder-closed", err.Error()}
		case len(found) == 0:
			trouble[folder] = Problem{Code: "no-music"}
		}
		for _, f := range found {
			if !seen[f.Path] {
				seen[f.Path] = true
				files = append(files, f)
			}
		}
	}
	return files, trouble
}

func (a *App) run(ctx context.Context, folders []string) Problem {
	files, trouble := findMusic(folders)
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
	a.tracks, a.failures, a.trouble, a.total, a.shelf = tracks, failures, trouble, len(todo), nil
	a.mu.Unlock()
	defer a.remember()
	a.emit()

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
