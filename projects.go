package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/stefankn/mixmate/internal/store"
)

// Project is a set of folders with one mix, as the interface lists it.
type Project struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	Folders []string `json:"folders"` // names
	Paths   []string `json:"paths"`   // of the folders
	Tracks  int      `json:"tracks"`  // when it was last open
	Length  float64  `json:"length"`  // of the mix in seconds, 0 without one
}

func describeProject(p store.Project) Project {
	out := Project{ID: p.ID, Name: p.Name, Folders: []string{}, Paths: []string{}, Tracks: p.Tracks, Length: p.Length}
	for _, path := range p.Folders {
		out.Folders = append(out.Folders, filepath.Base(path))
		out.Paths = append(out.Paths, path)
	}
	return out
}

// loadProjects reads the projects. The one that an older version left behind gets
// its name here.
func loadProjects(s *store.Store) ([]store.Project, error) {
	projects, err := s.Projects()
	if err != nil {
		return nil, err
	}
	for i, p := range projects {
		if p.Name != "" || len(p.Folders) == 0 {
			continue
		}
		for n, folder := range p.Folders {
			p.Folders[n] = filepath.Clean(folder)
		}
		p.Name = filepath.Base(p.Folders[0])
		if err := s.SetFolders(p.ID, p.Folders); err != nil {
			return nil, err
		}
		if err := s.RenameProject(p.ID, p.Name); err != nil {
			return nil, err
		}
		projects[i] = p
	}
	return projects, nil
}

func (a *App) currentProject() int64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.project
}

// NewProject asks for a folder, and makes and opens a project with it. It reports
// false if the user cancelled or it failed.
func (a *App) NewProject() bool {
	folder, ok := a.askFolder()
	if !ok {
		return false
	}
	a.control.Lock()
	defer a.control.Unlock()
	return a.create(folder)
}

// create makes and opens a project. The caller holds control.
func (a *App) create(folder string) bool {
	projects, err := a.store.Projects()
	if err != nil {
		a.report("library-read", err)
		return false
	}
	p := store.Project{Name: freeName(filepath.Base(folder), projects), Folders: []string{folder}}
	if p.ID, err = a.store.AddProject(p, 0); err != nil {
		a.report("project-save", err)
		return false
	}
	a.enter(p)
	return true
}

var numbered = regexp.MustCompile(`^(.+) \d+$`)

// freeName returns name, with a number behind it if another project has it. A copy
// of "Pop 2" is "Pop 3", but one of "Hits 2000" is "Hits 2000 2".
func freeName(name string, projects []store.Project) string {
	taken := func(name string) bool {
		return slices.ContainsFunc(projects, func(p store.Project) bool { return strings.EqualFold(p.Name, name) })
	}
	if !taken(name) {
		return name
	}
	if m := numbered.FindStringSubmatch(name); m != nil && taken(m[1]) {
		name = m[1]
	}
	for n := 2; ; n++ {
		if next := fmt.Sprintf("%s %d", name, n); !taken(next) {
			return next
		}
	}
}

// OpenProject switches to another project. A running analysis stops, and goes on
// when its project is opened again.
func (a *App) OpenProject(id int64) {
	if a.store == nil {
		return
	}
	a.control.Lock()
	defer a.control.Unlock()
	if id == a.currentProject() {
		return
	}
	if p, ok := a.findProject(id); ok {
		a.enter(p)
	}
}

func (a *App) findProject(id int64) (store.Project, bool) {
	projects, err := a.store.Projects()
	if err != nil {
		a.report("library-read", err)
		return store.Project{}, false
	}
	at := slices.IndexFunc(projects, func(p store.Project) bool { return p.ID == id })
	if at < 0 {
		return store.Project{}, false
	}
	return projects[at], true
}

// enter makes p the open project; an empty one closes the project. The caller holds
// control.
func (a *App) enter(p store.Project) {
	a.halt()
	a.mu.Lock()
	a.project, a.name, a.folders = p.ID, p.Name, p.Folders
	a.busy, a.halted, a.done, a.total = false, false, 0, 0
	a.problem, a.trouble, a.failures = Problem{}, map[string]Problem{}, map[string]Failure{}
	a.tracks, a.shelf = map[string]store.Track{}, nil
	a.mu.Unlock()
	if len(p.Folders) > 0 {
		a.start(p.Folders)
	}
	if p.ID != 0 {
		if err := a.store.OpenProject(p.ID); err != nil { // it only matters after a restart
			a.report("project-save", err)
		}
	}
	a.emit()
}

// longestName keeps the name of a project readable.
const longestName = 100

// RenameProject changes the name of a project. An empty name changes nothing.
func (a *App) RenameProject(id int64, name string) {
	name = strings.TrimSpace(name)
	if a.store == nil || name == "" {
		return
	}
	if letters := []rune(name); len(letters) > longestName {
		name = strings.TrimSpace(string(letters[:longestName]))
	}
	a.control.Lock()
	defer a.control.Unlock()
	if err := a.store.RenameProject(id, name); err != nil {
		a.report("project-save", err)
		return
	}
	a.mu.Lock()
	if id == a.project {
		a.name = name
	}
	a.mu.Unlock()
	a.emit()
}

// DuplicateProject copies a project with its folders and mix. It does not open the
// copy.
func (a *App) DuplicateProject(id int64) {
	if a.store == nil {
		return
	}
	a.control.Lock()
	defer a.control.Unlock()
	projects, err := a.store.Projects()
	if err != nil {
		a.report("library-read", err)
		return
	}
	for _, p := range projects {
		if p.ID != id {
			continue
		}
		p.Name = freeName(p.Name, projects)
		if _, err := a.store.AddProject(p, id); err != nil {
			a.report("project-save", err)
			return
		}
	}
	a.emit()
}

// DeleteProject removes a project and its mix. The music files and what is known
// about them stay.
func (a *App) DeleteProject(id int64) {
	if a.store == nil {
		return
	}
	a.control.Lock()
	defer a.control.Unlock()
	if id == a.currentProject() {
		a.halt() // it must not save anything about the project after this
	}
	if err := a.store.DeleteProject(id); err != nil {
		a.report("project-save", err)
		return
	}
	if id == a.currentProject() {
		a.enter(store.Project{})
		return
	}
	a.emit()
}

// remember saves how large the open project is, for the list of projects.
func (a *App) remember() {
	s, id := a.opened()
	if id == 0 {
		return
	}
	length := a.describeMix(a.savedMix(id), s).Length
	if err := a.store.SetSize(id, len(s.rows), length); err != nil {
		a.report("project-save", err)
	}
}
