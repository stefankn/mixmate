package store

import (
	"encoding/json"
	"fmt"
)

// Project is a set of music folders with one mix. What is known about the tracks
// themselves is shared by all projects.
type Project struct {
	ID      int64
	Name    string // empty if it comes from a version without projects
	Folders []string
	Mix     string // as the app writes it; empty without one
	// These two are for showing a project without opening it, so they are as old as
	// the last time that it was open.
	Tracks int
	Length float64 // of the mix, in seconds
}

// Projects returns all projects, the one opened last first.
func (s *Store) Projects() ([]Project, error) {
	rows, err := s.db.Query("SELECT id, name, folders, mix, tracks, length FROM projects ORDER BY opened DESC, id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Project
	for rows.Next() {
		var p Project
		var folders string
		if err := rows.Scan(&p.ID, &p.Name, &folders, &p.Mix, &p.Tracks, &p.Length); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(folders), &p.Folders); err != nil {
			return nil, fmt.Errorf("folders of project %d: %w", p.ID, err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// AddProject saves a new project and returns its id, which is never used again. The
// project counts as opened just as long ago as the one with id like; with 0 it was
// never opened.
func (s *Store) AddProject(p Project, like int64) (int64, error) {
	folders, err := json.Marshal(p.Folders)
	if err != nil {
		return 0, err
	}
	result, err := s.db.Exec(`INSERT INTO projects (name, folders, mix, tracks, length, opened)
		VALUES (?, ?, ?, ?, ?, COALESCE((SELECT opened FROM projects WHERE id = ?), 0))`,
		p.Name, string(folders), p.Mix, p.Tracks, p.Length, like)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// OpenProject remembers that this project was opened last.
func (s *Store) OpenProject(id int64) error {
	return s.change("UPDATE projects SET opened = (SELECT MAX(opened) + 1 FROM projects) WHERE id = ?", id)
}

// RenameProject changes the name of a project.
func (s *Store) RenameProject(id int64, name string) error {
	return s.change("UPDATE projects SET name = ? WHERE id = ?", name, id)
}

// SetFolders changes the folders of a project.
func (s *Store) SetFolders(id int64, folders []string) error {
	data, err := json.Marshal(folders)
	if err != nil {
		return err
	}
	return s.change("UPDATE projects SET folders = ? WHERE id = ?", string(data), id)
}

// Mix returns the mix of a project.
func (s *Store) Mix(id int64) (mix string, err error) {
	err = s.db.QueryRow("SELECT mix FROM projects WHERE id = ?", id).Scan(&mix)
	return mix, err
}

// SetMix changes the mix of a project and its length in seconds.
func (s *Store) SetMix(id int64, mix string, length float64) error {
	return s.change("UPDATE projects SET mix = ?, length = ? WHERE id = ?", mix, length, id)
}

// SetSize saves how many tracks a project has and how long its mix is.
func (s *Store) SetSize(id int64, tracks int, length float64) error {
	return s.change("UPDATE projects SET tracks = ?, length = ? WHERE id = ?", tracks, length, id)
}

// DeleteProject removes a project and its mix, but nothing about its tracks.
func (s *Store) DeleteProject(id int64) error {
	return s.change("DELETE FROM projects WHERE id = ?", id)
}

// change runs a statement that must change exactly one project.
func (s *Store) change(query string, values ...any) error {
	result, err := s.db.Exec(query, values...)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return fmt.Errorf("changed %d projects instead of one", n)
	}
	return nil
}
