package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"text/tabwriter"

	"github.com/stefankn/mixmate/internal/audio"
	"github.com/stefankn/mixmate/internal/embed"
	"github.com/stefankn/mixmate/internal/features"
	"github.com/stefankn/mixmate/internal/store"
)

const (
	patchLen = 2.0 // seconds that a patch covers, rounded
	cell     = 5.0 // seconds per character in the printed line

	// A separated vocal counts as singing within this many dB of its loud
	// parts; anything softer is mostly what the separation left behind.
	stemRange = 25.0
)

type listener struct {
	model *embed.Model
	voice *embed.Voice
}

func (l listener) hear(m audio.Mono) ([]float32, error) {
	patches, err := l.model.Patches(audio.Resample(m, embed.SampleRate).Samples)
	if err != nil {
		return nil, err
	}
	return l.voice.Vocals(patches)
}

// printVocals shows where each track has vocals. Songs with separated stems
// then show how often that is right.
func printVocals(folder string, tracks []store.Track, l listener) error {
	fmt.Printf("Vocals: # yes, + maybe, . none; one character is %.0f seconds\n\n", cell)
	out := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	for _, t := range tracks {
		fmt.Fprintf(out, "%s\t%s\n", filepath.Base(t.Path), line(features.VocalSpans(t.Vocals, embed.PatchSeconds, t.Duration)))
	}
	if err := out.Flush(); err != nil {
		return err
	}
	return l.checkStems(folder)
}

// line draws the level in the middle of every cell.
func line(spans []features.VocalSpan) string {
	var b strings.Builder
	for _, s := range spans {
		for cell*(float64(b.Len())+0.5) < s.End {
			b.WriteByte(".+#"[s.Level])
		}
	}
	return b.String()
}

// stemSong is a song with separated vocals, and what the classifier hears when
// they are back together.
type stemSong struct {
	name  string
	truth []bool
	heard []float32
}

// checkStems puts separated songs back together and compares the levels with how
// loud the vocals really are.
func (l listener) checkStems(folder string) error {
	var paths []string
	err := filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
		if err == nil && strings.EqualFold(d.Name(), "vocals.wav") {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil || len(paths) == 0 {
		return err
	}
	songs := make([]stemSong, len(paths))
	slots := make(chan struct{}, max(1, runtime.NumCPU()/2)) // limits how many songs are in memory
	var wg sync.WaitGroup
	for i, path := range paths {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			song, err := l.stemSong(path)
			if err != nil {
				log.Printf("skipped the stems of %s: %v", filepath.Base(filepath.Dir(path)), err)
				return
			}
			songs[i] = song
		})
	}
	wg.Wait()

	out := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(out, "\nSECONDS, BY STEMS\tSUNG: YES\tMAYBE\tNONE\tNOT SUNG: YES\tMAYBE\tNONE")
	var all [2][3]float64
	for _, s := range songs {
		if s.name == "" {
			continue
		}
		c := compare(s.truth, s.heard)
		printComparison(out, s.name, c)
		for i := range c {
			for j := range c[i] {
				all[i][j] += c[i][j]
			}
		}
	}
	printComparison(out, "together", all)
	return out.Flush()
}

func printComparison(out io.Writer, name string, c [2][3]float64) {
	fmt.Fprintf(out, "%s\t%.0f\t%.0f\t%.0f\t%.0f\t%.0f\t%.0f\n", name, c[1][2], c[1][1], c[1][0], c[0][2], c[0][1], c[0][0])
}

func (l listener) stemSong(path string) (stemSong, error) {
	s := stemSong{name: filepath.Base(filepath.Dir(path))}
	vocals, err := audio.Decode(path)
	if err != nil {
		return stemSong{}, err
	}
	rest, err := audio.Decode(filepath.Join(filepath.Dir(path), "accompaniment.wav"))
	if err != nil {
		return stemSong{}, err
	}
	if rest.Rate != vocals.Rate {
		return stemSong{}, errors.New("the stems have different sample rates")
	}
	mix := audio.Mono{Rate: vocals.Rate, Samples: make([]float32, min(len(vocals.Samples), len(rest.Samples)))}
	for i := range mix.Samples {
		mix.Samples[i] = vocals.Samples[i] + rest.Samples[i]
	}
	if s.heard, err = l.hear(mix); err != nil {
		return stemSong{}, err
	}
	s.truth = sung(vocals, len(s.heard))
	return s, nil
}

// sung reports for each of n patches whether the separated vocals are audible.
func sung(vocals audio.Mono, n int) []bool {
	levels := make([]float64, n)
	for i := range levels {
		start := int(float64(i) * embed.PatchSeconds * float64(vocals.Rate))
		end := min(start+int(patchLen*float64(vocals.Rate)), len(vocals.Samples))
		sum := 0.0
		for _, x := range vocals.Samples[min(start, end):end] {
			sum += float64(x) * float64(x)
		}
		levels[i] = 10 * math.Log10(sum/float64(max(1, end-start))+1e-12)
	}
	sorted := append([]float64(nil), levels...)
	sort.Float64s(sorted)
	loud := sorted[len(sorted)*9/10]
	out := make([]bool, n)
	for i, level := range levels {
		out[i] = level > loud-stemRange
	}
	return out
}

// compare returns the seconds by whether there is singing and by level.
func compare(truth []bool, heard []float32) (out [2][3]float64) {
	spans := features.VocalSpans(heard, embed.PatchSeconds, float64(len(heard))*embed.PatchSeconds)
	for i, t := range truth {
		for len(spans) > 1 && (float64(i)+0.5)*embed.PatchSeconds > spans[0].End {
			spans = spans[1:]
		}
		row := 0
		if t {
			row = 1
		}
		out[row][spans[0].Level] += embed.PatchSeconds
	}
	return out
}
