// Package store keeps analysis results in one SQLite file.
package store

import (
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"github.com/stefankn/mixmate/internal/features"
	"github.com/stefankn/mixmate/internal/section"
)

// migrations bring a database up to date, one version each. Never change one
// that has been released; add a new one.
var migrations = []string{`
CREATE TABLE tracks (
	id       INTEGER PRIMARY KEY,
	path     TEXT NOT NULL UNIQUE,
	size     INTEGER NOT NULL,
	modified INTEGER NOT NULL, -- Unix nanoseconds
	version  INTEGER NOT NULL, -- of the analysis
	title    TEXT NOT NULL,
	artist   TEXT NOT NULL,
	duration REAL NOT NULL,
	error    TEXT NOT NULL     -- empty if the analysis succeeded
);
CREATE TABLE sections (
	id               INTEGER PRIMARY KEY,
	track            INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
	whole            INTEGER NOT NULL, -- 1 for the row that covers the full track
	start            REAL NOT NULL,
	end              REAL NOT NULL,
	tempo            REAL NOT NULL,
	tempo_confidence REAL NOT NULL,
	key_tonic        INTEGER NOT NULL,
	key_minor        INTEGER NOT NULL,
	key_confidence   REAL NOT NULL,
	loudness         REAL NOT NULL,
	brightness       REAL NOT NULL,
	onsets           REAL NOT NULL
);
CREATE INDEX sections_track ON sections(track);
CREATE TABLE embeddings (
	section INTEGER NOT NULL REFERENCES sections(id) ON DELETE CASCADE,
	model   TEXT NOT NULL,
	vector  BLOB NOT NULL, -- little-endian float32
	PRIMARY KEY (section, model)
);`, `
CREATE TABLE settings (
	name  TEXT PRIMARY KEY,
	value TEXT NOT NULL
);`, `
CREATE TABLE ratings ( -- would the second track work after the first?
	first  INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
	second INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
	value  INTEGER NOT NULL, -- 1 is thumbs up, -1 is thumbs down
	rated  INTEGER NOT NULL, -- Unix seconds
	PRIMARY KEY (first, second)
);`, `
CREATE TABLE corrections ( -- made by the user; NULL where the measurement is used
	track     INTEGER PRIMARY KEY REFERENCES tracks(id) ON DELETE CASCADE,
	tempo     REAL,
	key_tonic INTEGER,
	key_minor INTEGER
);`, `
CREATE TABLE curves ( -- how a track develops; little-endian float32, evenly spaced
	track    INTEGER PRIMARY KEY REFERENCES tracks(id) ON DELETE CASCADE,
	loudness BLOB NOT NULL,
	bass     BLOB NOT NULL,
	beat     BLOB NOT NULL
);`, `
ALTER TABLE curves ADD COLUMN vocals BLOB NOT NULL DEFAULT x''; -- raw scores of the vocal classifier, one per patch
`, `
ALTER TABLE curves ADD COLUMN waveform BLOB NOT NULL DEFAULT x''; -- levels for drawing, evenly spaced
`, `
CREATE TABLE projects (
	id      INTEGER PRIMARY KEY AUTOINCREMENT, -- never used again after deleting
	name    TEXT NOT NULL,
	folders TEXT NOT NULL,              -- a JSON list of paths
	mix     TEXT NOT NULL DEFAULT '',   -- JSON, written by the app
	opened  INTEGER NOT NULL DEFAULT 0, -- the highest was opened last
	tracks  INTEGER NOT NULL DEFAULT 0, -- when it was last open
	length  REAL NOT NULL DEFAULT 0     -- of the mix, in seconds
);
-- Versions without projects had one list of folders and one mix; 0.1.0 had one
-- folder. The app adds the name.
INSERT INTO projects (name, folders, mix, opened)
SELECT '', folders, COALESCE((SELECT value FROM settings WHERE name = 'mix'), ''), 1
FROM (SELECT COALESCE(
	(SELECT value FROM settings WHERE name = 'folders' AND value != ''),
	(SELECT json_array(value) FROM settings WHERE name = 'folder' AND value != '')) AS folders)
WHERE folders IS NOT NULL AND folders != '[]';
`,
}

// File identifies one version of a music file.
type File struct {
	Path     string
	Size     int64
	Modified int64
}

// Section is a measured part of a track.
type Section struct {
	section.Span
	features.Summary
	Embedding []float32
}

// Track is an analysed file. If Error is set, there are no measurements.
type Track struct {
	File
	Version       int
	Title, Artist string
	Duration      float64
	Error         string
	Whole         Section
	Sections      []Section
	Curve         features.Curve
	Vocals        []float32 // from 0 to 1 per patch of the model; see features.VocalSpans
	Waveform      []float32 // see features.Waveform
}

// Store is safe for concurrent use.
type Store struct{ db *sql.DB }

// Open opens or creates the database at path.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	name := filepath.ToSlash(abs)
	if name[0] != '/' { // C:/... on Windows
		name = "/" + name
	}
	dsn := url.URL{Scheme: "file", Path: name,
		RawQuery: "_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite allows one writer
	s := &Store{db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return s, nil
}

func (s *Store) migrate() error {
	var version int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > len(migrations) {
		return fmt.Errorf("database version %d is newer than this app", version)
	}
	for ; version < len(migrations); version++ {
		err := s.transaction(func(tx *sql.Tx) error {
			_, err := tx.Exec(fmt.Sprintf("%s\nPRAGMA user_version = %d;", migrations[version], version+1))
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) transaction(f func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Current reports whether this exact file was analysed with this version.
func (s *Store) Current(f File, version int) (bool, error) {
	var one int
	err := s.db.QueryRow(`SELECT 1 FROM tracks WHERE path = ? AND size = ? AND modified = ? AND version = ?`,
		f.Path, f.Size, f.Modified, version).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// Save replaces everything known about a track.
func (s *Store) Save(t Track, model string) error {
	return s.transaction(func(tx *sql.Tx) error {
		// An upsert keeps the track's id, so other tables can refer to it.
		var id int64
		err := tx.QueryRow(`
			INSERT INTO tracks (path, size, modified, version, title, artist, duration, error)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (path) DO UPDATE SET size = excluded.size, modified = excluded.modified,
				version = excluded.version, title = excluded.title, artist = excluded.artist,
				duration = excluded.duration, error = excluded.error
			RETURNING id`,
			t.Path, t.Size, t.Modified, t.Version, t.Title, t.Artist, t.Duration, t.Error).Scan(&id)
		if err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM sections WHERE track = ?", id); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM curves WHERE track = ?", id); err != nil {
			return err
		}
		if t.Error != "" {
			return nil
		}
		_, err = tx.Exec("INSERT INTO curves (track, loudness, bass, beat, vocals, waveform) VALUES (?, ?, ?, ?, ?, ?)",
			id, encode(t.Curve.Loudness), encode(t.Curve.Bass), encode(t.Curve.Beat), encode(t.Vocals), encode(t.Waveform))
		if err != nil {
			return err
		}
		if err := saveSection(tx, id, true, t.Whole, model); err != nil {
			return err
		}
		for _, sec := range t.Sections {
			if err := saveSection(tx, id, false, sec, model); err != nil {
				return err
			}
		}
		return nil
	})
}

func saveSection(tx *sql.Tx, track int64, whole bool, s Section, model string) error {
	result, err := tx.Exec(`
		INSERT INTO sections (track, whole, start, end, tempo, tempo_confidence,
			key_tonic, key_minor, key_confidence, loudness, brightness, onsets)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		track, whole, s.Start, s.End, s.Tempo, s.TempoConfidence,
		s.Key.Tonic, s.Key.Minor, s.KeyConfidence, s.Loudness, s.Brightness, s.Onsets)
	if err != nil {
		return err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT INTO embeddings (section, model, vector) VALUES (?, ?, ?)", id, model, encode(s.Embedding))
	return err
}

// Tracks returns every stored track, sorted by path, with the embeddings of
// the given model.
func (s *Store) Tracks(model string) ([]Track, error) {
	rows, err := s.db.Query(`SELECT id, path, size, modified, version, title, artist, duration, error FROM tracks ORDER BY path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Track
	index := map[int64]int{}
	for rows.Next() {
		var id int64
		var t Track
		if err := rows.Scan(&id, &t.Path, &t.Size, &t.Modified, &t.Version, &t.Title, &t.Artist, &t.Duration, &t.Error); err != nil {
			return nil, err
		}
		index[id] = len(out)
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	parts, err := s.db.Query(`
		SELECT track, whole, start, end, tempo, tempo_confidence, key_tonic, key_minor, key_confidence,
			loudness, brightness, onsets, vector
		FROM sections JOIN embeddings ON embeddings.section = sections.id
		WHERE model = ? ORDER BY track, start`, model)
	if err != nil {
		return nil, err
	}
	defer parts.Close()
	for parts.Next() {
		var track int64
		var whole bool
		var vector []byte
		var p Section
		if err := parts.Scan(&track, &whole, &p.Start, &p.End, &p.Tempo, &p.TempoConfidence, &p.Key.Tonic, &p.Key.Minor,
			&p.KeyConfidence, &p.Loudness, &p.Brightness, &p.Onsets, &vector); err != nil {
			return nil, err
		}
		p.Embedding = decode(vector)
		t := &out[index[track]]
		if whole {
			t.Whole = p
		} else {
			t.Sections = append(t.Sections, p)
		}
	}
	if err := parts.Err(); err != nil {
		return nil, err
	}

	curves, err := s.db.Query("SELECT track, loudness, bass, beat, vocals, waveform FROM curves")
	if err != nil {
		return nil, err
	}
	defer curves.Close()
	for curves.Next() {
		var track int64
		var loudness, bass, beat, vocals, waveform []byte
		if err := curves.Scan(&track, &loudness, &bass, &beat, &vocals, &waveform); err != nil {
			return nil, err
		}
		t := &out[index[track]]
		t.Curve = features.Curve{Loudness: decode(loudness), Bass: decode(bass), Beat: decode(beat)}
		t.Vocals, t.Waveform = decode(vocals), decode(waveform)
	}
	return out, curves.Err()
}

// Names returns the title and artist of a track, empty if it is unknown.
func (s *Store) Names(path string) (title, artist string, err error) {
	err = s.db.QueryRow("SELECT title, artist FROM tracks WHERE path = ?", path).Scan(&title, &artist)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return title, artist, err
}

// Setting returns a saved setting, or an empty string.
func (s *Store) Setting(name string) (string, error) {
	var value string
	err := s.db.QueryRow("SELECT value FROM settings WHERE name = ?", name).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}

// SetSetting saves a setting.
func (s *Store) SetSetting(name, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings (name, value) VALUES (?, ?)
		ON CONFLICT (name) DO UPDATE SET value = excluded.value`, name, value)
	return err
}

// Rate saves whether the track at path second works after the one at path first:
// 1 for yes, -1 for no, 0 to remove the rating.
func (s *Store) Rate(first, second string, value int) error {
	if value == 0 {
		_, err := s.db.Exec(`DELETE FROM ratings WHERE first = (SELECT id FROM tracks WHERE path = ?)
			AND second = (SELECT id FROM tracks WHERE path = ?)`, first, second)
		return err
	}
	result, err := s.db.Exec(`
		INSERT INTO ratings (first, second, value, rated)
		SELECT a.id, b.id, ?, ? FROM tracks a, tracks b WHERE a.path = ? AND b.path = ?
		ON CONFLICT (first, second) DO UPDATE SET value = excluded.value, rated = excluded.rated`,
		value, time.Now().Unix(), first, second)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, errors.New("unknown track"))
	}
	return nil
}

// AllRatings returns every rating, by the paths of the first and second track.
func (s *Store) AllRatings() (map[[2]string]int, error) {
	rows, err := s.db.Query(`SELECT a.path, b.path, value FROM ratings
		JOIN tracks a ON a.id = first JOIN tracks b ON b.id = second`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[[2]string]int{}
	for rows.Next() {
		var pair [2]string
		var value int
		if err := rows.Scan(&pair[0], &pair[1], &value); err != nil {
			return nil, err
		}
		out[pair] = value
	}
	return out, rows.Err()
}

// Ratings returns the ratings of tracks after the one at path first, by path.
func (s *Store) Ratings(first string) (map[string]int, error) {
	rows, err := s.db.Query(`SELECT b.path, value FROM ratings
		JOIN tracks a ON a.id = first JOIN tracks b ON b.id = second WHERE a.path = ?`, first)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var path string
		var value int
		if err := rows.Scan(&path, &value); err != nil {
			return nil, err
		}
		out[path] = value
	}
	return out, rows.Err()
}

// Correction replaces measured values. A Tempo of 0 and a nil Key leave the
// measurement as it is.
type Correction struct {
	Tempo float64
	Key   *features.Key
}

// Correct saves the correction of the track at path, in place of an earlier one.
// It is kept when the track is analysed again.
func (s *Store) Correct(path string, c Correction) error {
	if c.Tempo == 0 && c.Key == nil {
		_, err := s.db.Exec("DELETE FROM corrections WHERE track = (SELECT id FROM tracks WHERE path = ?)", path)
		return err
	}
	var tempo, tonic, minor any
	if c.Tempo != 0 {
		tempo = c.Tempo
	}
	if c.Key != nil {
		tonic, minor = c.Key.Tonic, c.Key.Minor
	}
	result, err := s.db.Exec(`
		INSERT INTO corrections (track, tempo, key_tonic, key_minor)
		SELECT id, ?, ?, ? FROM tracks WHERE path = ?
		ON CONFLICT (track) DO UPDATE SET tempo = excluded.tempo,
			key_tonic = excluded.key_tonic, key_minor = excluded.key_minor`, tempo, tonic, minor, path)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, errors.New("unknown track"))
	}
	return nil
}

// Corrections returns all corrections, by path.
func (s *Store) Corrections() (map[string]Correction, error) {
	rows, err := s.db.Query("SELECT path, tempo, key_tonic, key_minor FROM corrections JOIN tracks ON tracks.id = track")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Correction{}
	for rows.Next() {
		var path string
		var tempo sql.NullFloat64
		var tonic sql.NullInt64
		var minor sql.NullBool
		if err := rows.Scan(&path, &tempo, &tonic, &minor); err != nil {
			return nil, err
		}
		c := Correction{Tempo: tempo.Float64}
		if tonic.Valid {
			c.Key = &features.Key{Tonic: int(tonic.Int64), Minor: minor.Bool}
		}
		out[path] = c
	}
	return out, rows.Err()
}

func encode(v []float32) []byte {
	out := make([]byte, 0, 4*len(v))
	for _, x := range v {
		out = binary.LittleEndian.AppendUint32(out, math.Float32bits(x))
	}
	return out
}

func decode(b []byte) []float32 {
	out := make([]float32, len(b)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return out
}
