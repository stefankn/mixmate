// Command analyze is a developer tool that analyses the music in a folder and
// prints the best matches for each track. Run it from the project root:
//
//	go run ./cmd/analyze testdata/tracks
//	go run ./cmd/analyze -pairs testdata/pairs.txt testdata/tracks
//	go run ./cmd/analyze -plan 60 -megamix testdata/tracks
//	go run ./cmd/analyze -vocals testdata/tracks
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/stefankn/mixmate/internal/embed"
	"github.com/stefankn/mixmate/internal/features"
	"github.com/stefankn/mixmate/internal/library"
	"github.com/stefankn/mixmate/internal/match"
	"github.com/stefankn/mixmate/internal/plan"
	"github.com/stefankn/mixmate/internal/store"
)

func main() {
	log.SetFlags(0)
	db := flag.String("db", ".mixmate/library.db", "database file")
	assets := flag.String("assets", "assets", "folder filled by tools/fetch")
	top := flag.Int("top", 10, "matches to print per track")
	pairs := flag.String("pairs", "", "file with known good pairs, to print their ranks")
	listen := flag.Int("listen", 0, "make a blind listening test with this many pairs instead")
	minutes := flag.Float64("plan", 0, "plan a mix of this many minutes instead")
	megamix := flag.Bool("megamix", false, "plan a megamix, which plays only a part of each song")
	part := flag.Float64("part", plan.MegamixPart, "seconds per song in a megamix")
	overlap := flag.Float64("overlap", 0, "seconds that songs overlap in a plan; 0 uses the default")
	vocals := flag.Bool("vocals", false, "print where each track has vocals instead")
	w := match.DefaultWeights
	flag.Float64Var(&w.Sound, "sound", w.Sound, "weight of sound")
	flag.Float64Var(&w.Key, "key", w.Key, "weight of key")
	flag.Float64Var(&w.Tempo, "tempo", w.Tempo, "weight of tempo")
	flag.Float64Var(&w.Energy, "energy", w.Energy, "weight of energy")
	flag.Parse()
	if flag.NArg() != 1 {
		log.Fatal("usage: analyze [options] <music folder>")
	}
	o := plan.Options{Length: *minutes * 60, Overlap: plan.MixOverlap, Weights: w}
	if *megamix {
		o.Part, o.Overlap = *part, plan.MegamixOverlap
	}
	if *overlap != 0 {
		o.Overlap = *overlap
	}
	if err := run(flag.Arg(0), *db, *assets, *pairs, *top, *listen, *vocals, w, o); err != nil {
		log.Fatal(err)
	}
}

func run(folder, db, assets, pairs string, top, listen int, vocals bool, w match.Weights, o plan.Options) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	files, err := library.Files(folder)
	if err != nil {
		return err
	}
	s, err := store.Open(db)
	if err != nil {
		return err
	}
	defer s.Close()
	model, voice, err := embed.LoadBoth(assets)
	if err != nil {
		return fmt.Errorf("%w (run: go run ./tools/fetch)", err)
	}
	defer model.Close()
	defer voice.Close()
	err = library.Update(ctx, s, files, library.WithModel(model, voice), func(t store.Track, done, total int, err error) {
		status := "analysed"
		if err != nil {
			status = "skipped (" + err.Error() + ")"
		}
		log.Printf("%d/%d %s %s", done, total, status, filepath.Base(t.Path))
	})
	if err != nil {
		return err
	}

	stored, err := s.Tracks(embed.ModelName)
	if err != nil {
		return err
	}
	// The database can also hold other folders and deleted files.
	present := map[string]bool{}
	for _, f := range files {
		present[f.Path] = true
	}
	var (
		tracks    []store.Track
		items     []match.Item
		summaries []features.Summary
	)
	for _, t := range stored {
		if present[t.Path] && t.Error == "" {
			tracks = append(tracks, t)
			items = append(items, match.Item{Summary: t.Whole.Summary, Embedding: t.Whole.Embedding})
			summaries = append(summaries, t.Whole.Summary)
		}
	}

	if vocals {
		return printVocals(folder, tracks, listener{model, voice})
	}
	for i, song := range library.Songs(tracks) {
		items[i].Song = song
	}
	if listen > 0 {
		return writeListeningTest(filepath.Dir(db), pairs, listen, tracks, items, w)
	}

	if o.Length != 0 {
		return printPlan(s, tracks, items, o)
	}

	energy := features.Energy(summaries)
	out := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	defer out.Flush()
	fmt.Fprintln(out, "TRACK\tBPM\tSURE\tKEY\tCODE\tSURE\tENERGY")
	for i, t := range tracks {
		m := t.Whole
		fmt.Fprintf(out, "%s\t%.1f\t%.2f\t%s\t%s\t%.2f\t%.2f\n", name(t), m.Tempo, m.TempoConfidence,
			m.Key, m.Key.Camelot(), m.KeyConfidence, energy[i])
	}
	if pairs != "" {
		return printPairs(out, pairs, tracks, items, w)
	}
	for i, t := range tracks {
		fmt.Fprintf(out, "\n%s\n#\tMATCH\tSCORE\tSOUND\tKEY\tTEMPO\tENERGY\tHOW\n", name(t))
		for n, m := range match.Rank(items, i, w) {
			if n == top {
				break
			}
			fmt.Fprintf(out, "%d\t%s\t%s\n", n+1, name(tracks[m.Index]), details(m))
		}
	}
	return nil
}

func name(t store.Track) string {
	artist, title := library.Names(t)
	if artist == "" {
		return title
	}
	return artist + " - " + title
}

func details(m match.Match) string {
	how := m.Transition()
	if m.Shift != 0 {
		how += fmt.Sprintf(", shift %+d semitone", m.Shift)
	}
	return fmt.Sprintf("%.2f\t%.2f\t%.2f\t%.2f\t%.2f\t%s", m.Score, m.Sound, m.Key, m.Tempo, m.Energy, how)
}

// printPairs shows how high each track of a known pair ranks for the other.
func printPairs(out *tabwriter.Writer, path string, tracks []store.Track, items []match.Item, w match.Weights) error {
	known, absent, err := readPairs(path, tracks)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "\nKNOWN PAIR\tRANK\tSCORE\tSOUND\tKEY\tTEMPO\tENERGY\tHOW")
	var ranks []int
	for _, k := range known {
		for _, p := range [][2]int{{k[0], k[1]}, {k[1], k[0]}} {
			ranked := match.Rank(items, p[0], w)
			for n, m := range ranked {
				if items[m.Index].Song == items[p[1]].Song {
					ranks = append(ranks, n+1)
					fmt.Fprintf(out, "%s > %s\t%d of %d\t%s\n", tracks[p[0]].Title, tracks[p[1]].Title, n+1, len(ranked), details(m))
				}
			}
		}
	}
	if len(ranks) > 0 {
		sort.Ints(ranks)
		inTop := sort.SearchInts(ranks, 11)
		// Every pair counts twice, so there are two middle values.
		median := float64(ranks[len(ranks)/2-1]+ranks[len(ranks)/2]) / 2
		fmt.Fprintf(out, "\n%d of %d ranks in the top 10, median %.1f\n", inTop, len(ranks), median)
	}
	if absent > 0 {
		fmt.Fprintf(out, "%d pairs have a track that is not in this folder\n", absent)
	}
	return nil
}

// readPairs returns the known pairs as positions in tracks, and how many pairs
// have a track that is not there.
func readPairs(path string, tracks []store.Track) (pairs [][2]int, absent int, err error) {
	index := map[string]int{}
	for i, t := range tracks {
		index[filepath.Base(t.Path)] = i
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		left, right, ok := strings.Cut(lines.Text(), "|")
		if !ok {
			continue
		}
		a, okA := index[strings.TrimSpace(left)]
		b, okB := index[strings.TrimSpace(right)]
		if okA && okB {
			pairs = append(pairs, [2]int{a, b})
		} else {
			absent++
		}
	}
	return pairs, absent, lines.Err()
}
