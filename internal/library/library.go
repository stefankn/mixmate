// Package library finds music files and keeps their analysis up to date.
package library

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/dhowden/tag"

	"github.com/stefankn/mixmate/internal/audio"
	"github.com/stefankn/mixmate/internal/embed"
	"github.com/stefankn/mixmate/internal/features"
	"github.com/stefankn/mixmate/internal/section"
	"github.com/stefankn/mixmate/internal/store"
)

// AnalysisVersion must go up whenever a change alters stored results, so that
// old ones are calculated again.
const AnalysisVersion = 4

// Analyzer measures one file.
type Analyzer func(store.File) (store.Track, error)

// Progress is called after each file, from one goroutine at a time. err is set
// if the file was skipped because it could not be read or analysed.
type Progress func(t store.Track, done, total int, err error)

// Files lists the music files under root, without separated vocals and other
// stems.
func Files(root string) ([]store.File, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	var out []store.File
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return err
			}
			return nil // an unreadable subfolder must not stop the scan
		}
		// Also skips the "._" files macOS leaves on external drives.
		if strings.HasPrefix(d.Name(), ".") && path != root {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".mp3", ".wav", ".flac":
		default:
			return nil
		}
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		out = append(out, store.File{Path: path, Size: info.Size(), Modified: info.ModTime().UnixNano()})
		return nil
	})
	return withoutStems(out), err
}

// Pending returns the files that are new, changed, or were analysed by an older
// version.
func Pending(s *store.Store, files []store.File) ([]store.File, error) {
	var out []store.File
	for _, f := range files {
		current, err := s.Current(f, AnalysisVersion)
		if err != nil {
			return nil, err
		}
		if !current {
			out = append(out, f)
		}
	}
	return out, nil
}

// Update analyses the files that are new or changed. A file that fails is
// recorded with its error and does not stop the others. Results are saved one
// by one, so cancelling keeps what is finished.
func Update(ctx context.Context, s *store.Store, files []store.File, analyze Analyzer, progress Progress) error {
	todo, err := Pending(s, files)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	jobs := make(chan store.File)
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		done int
	)
	for range min(len(todo), max(1, runtime.NumCPU()/2)) {
		wg.Go(func() {
			for f := range jobs {
				t, failure := analyze(f)
				t.File, t.Version = f, AnalysisVersion
				if failure != nil {
					t.Error = failure.Error()
				}
				// A file that cannot be opened may be fine next time, so only
				// remember failures of its content.
				var unreadable *fs.PathError
				if !errors.As(failure, &unreadable) {
					if err := s.Save(t, embed.ModelName); err != nil {
						cancel(err)
						return
					}
				}
				mu.Lock()
				done++
				if progress != nil {
					progress(t, done, len(todo), failure)
				}
				mu.Unlock()
			}
		})
	}
feed:
	for _, f := range todo {
		select {
		case jobs <- f:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()
	return context.Cause(ctx)
}

// WithModel returns the real Analyzer, with the sound model and the vocal classifier.
func WithModel(model *embed.Model, voice *embed.Voice) Analyzer {
	return func(f store.File) (store.Track, error) {
		t := store.Track{}
		t.Title, t.Artist = names(f.Path)
		full, err := audio.Decode(f.Path)
		if err != nil {
			return t, err
		}
		t.Duration = float64(len(full.Samples)) / float64(full.Rate)

		patches, err := model.Patches(audio.Resample(full, embed.SampleRate).Samples)
		if err != nil {
			return t, err
		}
		if t.Vocals, err = voice.Vocals(patches); err != nil {
			return t, err
		}
		t.Waveform = features.Waveform(full.Samples)
		measured := features.Analyze(full)
		t.Whole = store.Section{
			Span:      section.Span{Start: 0, End: t.Duration},
			Summary:   measured.Whole(),
			Embedding: embed.Average(patches),
		}
		t.Curve = measured.Curve()
		for _, span := range section.Fixed(t.Duration) {
			t.Sections = append(t.Sections, store.Section{
				Span:      span,
				Summary:   measured.Between(span.Start, span.End),
				Embedding: embed.Average(embed.Between(patches, span.Start, span.End)),
			})
		}
		return t, nil
	}
}

// names reads title and artist from the tags, or uses the file name.
func names(path string) (title, artist string) {
	title = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	f, err := os.Open(path)
	if err != nil {
		return title, ""
	}
	defer f.Close()
	defer func() { recover() }() // damaged tags only cost us the names
	m, err := tag.ReadFrom(f)
	if err != nil {
		return title, ""
	}
	if s := strings.TrimSpace(m.Title()); s != "" {
		title = s
	}
	return title, strings.TrimSpace(m.Artist())
}
