package library

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stefankn/mixmate/internal/embed"
	"github.com/stefankn/mixmate/internal/store"
)

func setup(t *testing.T, names ...string) (string, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		path := filepath.Join(dir, n)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return dir, s
}

func TestUpdateOnlyAnalysesChanges(t *testing.T) {
	dir, s := setup(t, "a.mp3", "sub/B.FLAC", "bad.wav", "locked.wav", "notes.txt", "._a.mp3", ".hidden/c.mp3")
	var calls atomic.Int32
	analyze := func(f store.File) (store.Track, error) {
		calls.Add(1)
		switch filepath.Base(f.Path) {
		case "bad.wav":
			return store.Track{}, errors.New("damaged")
		case "locked.wav":
			return store.Track{}, &fs.PathError{Op: "open", Path: f.Path, Err: fs.ErrPermission}
		}
		return store.Track{Title: "ok", Whole: store.Section{Embedding: []float32{1}}}, nil
	}
	run := func(want int32) {
		t.Helper()
		files, err := Files(dir)
		if err != nil || len(files) != 4 {
			t.Fatalf("got %d files, %v", len(files), err)
		}
		calls.Store(0)
		if err := Update(context.Background(), s, files, analyze, nil); err != nil {
			t.Fatal(err)
		}
		if got := calls.Load(); got != want {
			t.Errorf("analysed %d files, want %d", got, want)
		}
	}
	run(4)
	run(1) // only the file that could not be opened
	if err := os.WriteFile(filepath.Join(dir, "a.mp3"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(2)

	tracks, err := s.Tracks(embed.ModelName)
	if err != nil || len(tracks) != 3 {
		t.Fatalf("got %d tracks, %v", len(tracks), err)
	}
	if tracks[1].Error != "damaged" {
		t.Errorf("got %+v", tracks[1])
	}
}

func TestUpdateStopsWhenCancelled(t *testing.T) {
	dir, s := setup(t, "a.mp3", "b.mp3")
	files, err := Files(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = Update(ctx, s, files, func(store.File) (store.Track, error) { return store.Track{}, nil }, nil)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}
