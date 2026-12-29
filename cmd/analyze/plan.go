package main

import (
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/stefankn/mixmate/internal/library"
	"github.com/stefankn/mixmate/internal/match"
	"github.com/stefankn/mixmate/internal/plan"
	"github.com/stefankn/mixmate/internal/store"
)

// printPlan plans a mix. Versions without vocals or music are left out.
func printPlan(s *store.Store, tracks []store.Track, items []match.Item, o plan.Options) error {
	rated, err := s.AllRatings()
	if err != nil {
		return err
	}
	usable := make([]plan.Track, len(tracks))
	index := map[string]int{}
	for i, t := range tracks {
		index[t.Path] = i
		usable[i] = plan.Track{
			Item: items[i], Duration: t.Duration, Skip: library.Partial(t.Title),
			Intro: t.Curve.Intro().Seconds > 0, Outro: t.Curve.Outro().Seconds > 0,
		}
	}
	o.Ratings = map[[2]int]int{}
	for pair, value := range rated {
		first, ok1 := index[pair[0]]
		second, ok2 := index[pair[1]]
		if ok1 && ok2 {
			o.Ratings[[2]int{first, second}] = value
		}
	}
	p, err := plan.Make(usable, o)
	if err != nil {
		return err
	}

	out := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(out, "#\tSTART\tPLAYED\tTRACK\tDRIVE\tWANTED\tBPM\tCODE\tSCORE\tHOW")
	total := 0.0
	for n, step := range p.Steps {
		t := tracks[step.Index]
		score, how := "", ""
		if n > 0 {
			score, how = fmt.Sprintf("%.2f", step.Match.Score), step.Match.Transition()
			total += step.Match.Score
		} else if usable[step.Index].Intro {
			how = "intro"
		}
		if n == len(p.Steps)-1 && usable[step.Index].Outro {
			how += ", outro"
		}
		fmt.Fprintf(out, "%d\t%s\t%s\t%s\t%.2f\t%.2f\t%.1f\t%s\t%s\t%s\n", n+1, clock(step.Start), clock(step.Played),
			name(t), step.Drive, step.Target, t.Whole.Tempo, t.Whole.Key.Camelot(), score, how)
	}
	if err := out.Flush(); err != nil {
		return err
	}
	fmt.Printf("\n%d songs, %s", len(p.Steps), clock(p.Length))
	if len(p.Steps) > 1 {
		fmt.Printf(", mean score %.2f", total/float64(len(p.Steps)-1))
	}
	fmt.Println()
	if p.Short {
		fmt.Printf("There are not enough songs for %s.\n", clock(o.Length))
	}
	return nil
}

// clock writes seconds as minutes:seconds.
func clock(seconds float64) string {
	s := int(seconds + 0.5)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}
