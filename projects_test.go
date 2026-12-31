package main

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stefankn/mixmate/internal/store"
)

func names(s State) []string {
	out := []string{}
	for _, p := range s.Projects {
		out = append(out, p.Name)
	}
	return out
}

func quote(s string) string {
	data, _ := json.Marshal(s) // also for the backslashes of Windows
	return string(data)
}

func newProject(t *testing.T, a *App, folder string) State {
	t.Helper()
	a.pick = func(string) (string, error) { return folder, nil }
	if !a.NewProject() {
		t.Fatal("made no project")
	}
	return waitFor(t, a, "result", idle)
}

func TestProjects(t *testing.T) {
	database := filepath.Join(t.TempDir(), "library.db")
	first, second := musicFolder(t, "a.mp3", "b.mp3", "c.mp3"), musicFolder(t, "d.mp3")
	a := newApp(t, database, measure)
	if s := a.State(); s.Project != 0 || len(s.Projects) != 0 {
		t.Fatalf("first launch: %+v", s)
	}
	choose(a, first) // the first folder makes a project
	pop := waitFor(t, a, "result", idle)
	if pop.Project == 0 || pop.Name != filepath.Base(first) || !slices.Equal(names(pop), []string{pop.Name}) {
		t.Fatalf("got %+v", pop)
	}
	a.RenameProject(pop.Project, "  Pop ")
	a.RenameProject(pop.Project, " ")
	at := func(name string) string { return filepath.Join(first, name+".mp3") }
	if _, err := a.ChangeMix([]MixTrack{{at("a"), true}, {at("b"), false}}, []string{at("c")}); err != nil {
		t.Fatal(err)
	}
	if err := a.Rate(at("a"), at("b"), 1); err != nil {
		t.Fatal(err)
	}

	a.pick = func(string) (string, error) { return "", nil }
	if a.NewProject() || len(a.State().Projects) != 1 {
		t.Error("made a project without a folder")
	}
	dance := newProject(t, a, second)
	a.RenameProject(dance.Project, "Dance")
	if s := a.State(); s.Name != "Dance" || !slices.Equal(names(s), []string{"Dance", "Pop"}) || len(s.Tracks) != 1 ||
		len(s.Folders) != 1 || len(a.Mix().Steps) != 0 {
		t.Errorf("got %+v", s)
	}
	if p := a.State().Projects[1]; p.Tracks != 3 || p.Length == 0 || p.Paths[0] != first || p.Folders[0] != filepath.Base(first) {
		t.Errorf("got %+v", p)
	}

	// The copy has the same mix, which then goes its own way. Ratings are shared.
	a.DuplicateProject(pop.Project)
	s := a.State()
	if s.Project != dance.Project || !slices.Equal(names(s), []string{"Dance", "Pop", "Pop 2"}) {
		t.Fatalf("got %+v", s)
	}
	copied := s.Projects[2].ID
	a.OpenProject(copied)
	waitFor(t, a, "result", idle)
	if m := a.Mix(); !slices.Equal(mixPaths(m), []string{at("a"), at("b")}) || !m.Steps[0].Locked || len(m.Removed) != 1 {
		t.Errorf("copied mix: %+v", m)
	}
	if _, err := a.ChangeMix([]MixTrack{{at("c"), false}}, nil); err != nil {
		t.Fatal(err)
	}
	if m := a.Matches(at("a")); !slices.ContainsFunc(m.Matches, func(m MatchRow) bool { return m.Rating == 1 }) {
		t.Error("the rating is not shared")
	}
	a.OpenProject(12345) // changes nothing
	a.OpenProject(pop.Project)
	waitFor(t, a, "result", idle)
	if m := a.Mix(); len(m.Steps) != 2 {
		t.Errorf("the copy changed the mix of the original: %+v", m)
	}

	// The project opened last comes back, and nothing is analysed again.
	a.close()
	a = newApp(t, database, func(f store.File) (store.Track, error) {
		t.Errorf("%s was analysed again", f.Path)
		return measure(f)
	})
	s = waitFor(t, a, "result after reopening", idle)
	if s.Project != pop.Project || s.Name != "Pop" || len(s.Tracks) != 3 || !slices.Equal(names(s), []string{"Pop", "Pop 2", "Dance"}) {
		t.Errorf("after a restart: %+v", s)
	}

	a.DeleteProject(copied)
	if s := a.State(); s.Project != pop.Project || len(s.Projects) != 2 || len(s.Tracks) != 3 {
		t.Errorf("after deleting another project: %+v", s)
	}
	a.DeleteProject(pop.Project)
	if s := a.State(); s.Project != 0 || len(s.Projects) != 1 || len(s.Tracks) != 0 || len(s.Folders) != 0 || len(a.Mix().Steps) != 0 {
		t.Errorf("after deleting the open project: %+v", s)
	}
	if _, err := a.ChangeMix(nil, nil); err != errMixSave {
		t.Errorf("saved a mix without a project: %v", err)
	}
	if again := newProject(t, a, first); again.Project <= copied || len(again.Tracks) != 3 || len(a.Mix().Steps) != 0 {
		t.Errorf("a new project with the same folder: %+v", again)
	}
	for _, p := range a.State().Projects {
		a.DeleteProject(p.ID)
	}
	a.close()
	if s := newApp(t, database, measure).State(); len(s.Projects) != 0 || s.Project != 0 {
		t.Errorf("projects are back after a restart: %+v", s)
	}
}

func TestSwitchDuringAnalysis(t *testing.T) {
	started, release := make(chan struct{}, 100), make(chan struct{})
	many := []string{}
	for _, c := range "abcdefghijklmnopqrstuvwxyz" {
		many = append(many, string(c)+".mp3")
	}
	large, small := musicFolder(t, many...), musicFolder(t, "small.mp3")
	a := newApp(t, filepath.Join(t.TempDir(), "library.db"), func(f store.File) (store.Track, error) {
		started <- struct{}{}
		<-release
		return measure(f)
	})
	choose(a, large)
	<-started
	project := a.State().Project
	go func() {
		time.Sleep(50 * time.Millisecond)
		close(release)
	}()
	s := newProject(t, a, small)
	if len(s.Tracks) != 1 || s.Halted {
		t.Fatalf("got %+v", s)
	}
	if saved := s.Projects[1].Tracks; saved == 0 || saved == len(many) {
		t.Errorf("%d tracks were ready after switching", saved)
	}
	a.OpenProject(project)
	if s := waitFor(t, a, "result", idle); len(s.Tracks) != len(many) || s.Done == len(many) || s.Halted {
		t.Errorf("after going back: %d tracks, %d analysed", len(s.Tracks), s.Done)
	}
}

func TestFreeName(t *testing.T) {
	projects := []store.Project{{Name: "Pop"}, {Name: "Pop 2"}, {Name: "Hits 2000"}}
	for name, want := range map[string]string{"Dance": "Dance", "Pop": "Pop 3", "pop 2": "pop 3", "Hits 2000": "Hits 2000 2"} {
		if got := freeName(name, projects); got != want {
			t.Errorf("%q becomes %q, want %q", name, got, want)
		}
	}
}

// Older versions had no projects: 0.1.0 had one folder, and the version after it
// several.
func TestProjectOfOldVersion(t *testing.T) {
	music, more := musicFolder(t, "a.mp3", "b.mp3"), musicFolder(t, "c.mp3")
	never := func(f store.File) (store.Track, error) {
		t.Errorf("%s was analysed again", f.Path)
		return measure(f)
	}
	for _, folders := range [][]string{{music}, {music, more}, nil} {
		database := filepath.Join(t.TempDir(), "library.db")
		a := newApp(t, database, measure)
		for _, f := range folders {
			choose(a, f)
			waitFor(t, a, "result", idle)
		}
		mix := `{"Options":{"minutes":30,"part":90},"Tracks":[{"path":` + quote(filepath.Join(music, "b.mp3")) + `,"locked":true}]}`
		a.close()

		db, err := sql.Open("sqlite", database)
		if err != nil {
			t.Fatal(err)
		}
		statements := [][]any{{"DROP TABLE projects"}, {"PRAGMA user_version = 7"}}
		switch len(folders) {
		case 1:
			statements = append(statements, []any{"INSERT INTO settings VALUES ('folder', ?)", music})
		case 2:
			// The old setting of 0.1.0 was still there, but no longer counted.
			statements = append(statements, []any{"INSERT INTO settings VALUES ('folder', ?)", "/old"},
				[]any{"INSERT INTO settings VALUES ('folders', ?)", "[" + quote(music) + "," + quote(more) + "]"})
		}
		if len(folders) > 0 {
			statements = append(statements, []any{"INSERT INTO settings VALUES ('mix', ?)", mix})
		}
		for _, s := range statements {
			if _, err := db.Exec(s[0].(string), s[1:]...); err != nil {
				t.Fatal(err)
			}
		}
		db.Close()

		a = newApp(t, database, never)
		s := waitFor(t, a, "result", idle)
		if len(folders) == 0 {
			if len(s.Projects) != 0 {
				t.Errorf("made a project from nothing: %+v", s)
			}
			continue
		}
		if len(s.Projects) != 1 || s.Name != filepath.Base(music) || !slices.Equal(s.Projects[0].Paths, folders) || len(s.Tracks) != len(folders)+1 {
			t.Fatalf("got %+v", s)
		}
		if m := a.Mix(); len(m.Steps) != 1 || !m.Steps[0].Locked || m.Options.Minutes != 30 || s.Projects[0].Length != m.Length {
			t.Errorf("got mix %+v", m)
		}
		a.DeleteProject(s.Project)
		a.close()
		if s := newApp(t, database, measure).State(); len(s.Projects) != 0 {
			t.Errorf("the old folders came back: %+v", s)
		}
	}
}
