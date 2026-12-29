// Package plan chooses and orders tracks for a mix that builds up until the end.
// Only an outro, as the last track, may be calmer.
package plan

import (
	"errors"
	"math"
	"slices"
	"sort"

	"github.com/stefankn/mixmate/internal/features"
	"github.com/stefankn/mixmate/internal/match"
)

const (
	// MixOverlap is how long songs overlap in a normal mix, in seconds. In a mix
	// by Stefan the median was 13 bars, which is this long at 100 BPM.
	MixOverlap = 30
	// MegamixPart and MegamixOverlap are a starting point for a megamix, in
	// seconds.
	MegamixPart    = 90
	MegamixOverlap = 15

	landing    = 0.4 // the lowest drive wanted for an outro
	longest    = 12 * 60
	tempoShare = 0.5 // how much tempo counts in the drive; the rest is energy

	// How the parts of a plan weigh against the match score, which runs from 0
	// to 1. The curve counts squared, so small dips cost little.
	curveCost  = 3
	edgeBonus  = 0.3 // for an intro at the start or an outro at the end
	ratedBonus = 0.2 // for a transition with a thumbs up
	lengthCost = 2   // per mix length too long or too short

	width  = 200 // unfinished plans that are kept at every step
	passes = 10  // the most that a finished plan is gone through to reorder it
)

// Track is a track that a plan can use.
type Track struct {
	match.Item
	Duration     float64 // seconds
	Intro, Outro bool    // suits the start or the end of a mix
}

// Options describe the mix to plan.
type Options struct {
	Length  float64 // seconds
	Part    float64 // the most that is played of a song, in seconds; 0 plays all of it
	Overlap float64 // seconds
	Weights match.Weights
	Ratings map[[2]int]int // of the second track after the first: 1 is good, -1 is never used
}

// Step is one track in a plan.
type Step struct {
	Index  int         // position in the library
	Start  float64     // seconds from the start of the mix
	Played float64     // seconds, including overlaps
	Drive  float64     // energy and tempo, ranked from 0 to 1 among the usable tracks
	Target float64     // the drive wanted at this point
	Match  match.Match // with the track before; empty for the first
}

// Plan is a mix.
type Plan struct {
	Steps  []Step
	Length float64 // seconds
	// Short means that there are not enough songs for the length asked for, or
	// that ratings rule out too many transitions.
	Short bool
}

// state is an unfinished plan.
type state struct {
	tracks []int // positions in the library, in order
	songs  map[int]bool
	end    float64 // seconds
	score  float64 // sum over the tracks
}

// planner holds what stays the same during one search.
type planner struct {
	Options
	library []Track
	items   []match.Item
	usable  []int
	drive   []float64
	matches map[int]map[int]match.Match // by first and second track, filled when needed
}

// Make plans a mix. No song is used twice. The same input gives the same plan.
func Make(library []Track, o Options) (Plan, error) {
	if !(o.Length > 0) || math.IsInf(o.Length, 0) || !(o.Overlap >= 0) || !(o.Part >= 0) {
		return Plan{}, errors.New("the length, part and overlap of a mix must be positive")
	}
	if o.Part > 0 && o.Part <= 2*o.Overlap {
		return Plan{}, errors.New("the part of each song must be longer than two overlaps")
	}
	p := &planner{Options: o, library: library, matches: map[int]map[int]match.Match{}}
	// The time that each song can add, to know how long a mix can be.
	songs := map[int]float64{}
	for i, t := range library {
		p.items = append(p.items, t.Item)
		if t.Duration <= 2*o.Overlap || t.Duration > longest { // a jingle, or a whole mix
			continue
		}
		p.usable = append(p.usable, i)
		songs[p.song(i)] = max(songs[p.song(i)], p.played(i)-o.Overlap)
	}
	if len(p.usable) == 0 {
		return Plan{Short: true}, nil
	}
	possible := o.Overlap
	for _, s := range songs {
		possible += s
	}
	p.Length = min(o.Length, possible)
	p.measureDrive()

	best := p.search()
	if len(best.tracks) == 0 {
		return Plan{}, errors.New("the mix is too short for one song")
	}
	p.reorder(best.tracks)
	out := Plan{Length: best.end}
	for n, i := range best.tracks {
		s := Step{Index: i, Played: p.played(i), Drive: p.drive[i]}
		if n > 0 {
			before := out.Steps[n-1]
			s.Start = before.Start + before.Played - o.Overlap
			s.Match = p.after(before.Index)[i]
		}
		s.Target = p.target(s.Start, s.Played)
		if n == len(best.tracks)-1 && library[i].Outro {
			s.Target = p.outroTarget(i, s.Target)
		}
		out.Steps = append(out.Steps, s)
	}
	// Half a track is the most that a plan normally misses its length by.
	out.Short = o.Length-out.Length > out.Steps[len(out.Steps)-1].Played/2
	return out, nil
}

// search builds plans one track at a time and keeps the best ones, so one good
// transition does not force bad ones later.
func (p *planner) search() state {
	type option struct {
		from       int // position in states
		track      int
		end, score float64
	}
	states := []state{{songs: map[int]bool{}}}
	var best, deepest state
	bestValue := math.Inf(-1)
	for len(states) > 0 {
		deepest = states[0]
		var options []option
		finished := option{from: -1}
		for n, s := range states {
			for _, i := range p.usable {
				if s.songs[p.song(i)] {
					continue
				}
				start, gain := 0.0, 0.0
				if len(s.tracks) == 0 {
					if p.library[i].Intro {
						gain = edgeBonus
					}
				} else {
					last := s.tracks[len(s.tracks)-1]
					rating := p.Ratings[[2]int{last, i}]
					if rating < 0 {
						continue
					}
					start = s.end - p.Overlap
					gain = p.after(last)[i].Score + ratedBonus*float64(rating)
				}
				target := p.target(start, p.played(i))
				next := option{n, i, start + p.played(i), s.score + gain - p.cost(i, target)}
				if next.end < p.Length {
					options = append(options, next)
				}
				if math.Abs(next.end-p.Length) > p.played(i)/2 {
					continue
				}
				total := next.score
				if p.library[i].Outro {
					total = s.score + gain + edgeBonus - p.cost(i, p.outroTarget(i, target))
				}
				value := total/float64(len(s.tracks)+1) - lengthCost*math.Abs(next.end-p.Length)/p.Length
				if value > bestValue {
					bestValue, finished = value, next
				}
			}
		}
		grow := func(o option) state {
			s := states[o.from]
			songs := map[int]bool{p.song(o.track): true}
			for song := range s.songs {
				songs[song] = true
			}
			return state{append(slices.Clone(s.tracks), o.track), songs, o.end, o.score}
		}
		if finished.from >= 0 {
			best = grow(finished)
		}
		sort.SliceStable(options, func(a, b int) bool { return options[a].score > options[b].score })
		var next []state
		for _, o := range options[:min(width, len(options))] {
			next = append(next, grow(o))
		}
		states = next
	}
	if best.tracks == nil { // thumbs down left no way to reach the length
		return deepest
	}
	return best
}

// reorder moves single tracks to a better place, which leaves the length the same.
// The search leaves songs that fit nowhere until last, so without this a mix that
// uses nearly every song ends with its calmest ones.
func (p *planner) reorder(tracks []int) {
	value := p.value(tracks)
	for range passes {
		improved := false
		for from := range tracks {
			rest := slices.Delete(slices.Clone(tracks), from, from+1)
			var better []int
			for to := range tracks {
				moved := slices.Insert(slices.Clone(rest), to, tracks[from])
				if v := p.value(moved); v > value+1e-9 {
					value, better = v, moved
				}
			}
			if better != nil {
				copy(tracks, better)
				improved = true
			}
		}
		if !improved {
			return
		}
	}
}

// value adds up how good a finished plan is, in the same way as search.
func (p *planner) value(tracks []int) float64 {
	sum, start := 0.0, 0.0
	for n, i := range tracks {
		target := p.target(start, p.played(i))
		if n == 0 {
			if p.library[i].Intro {
				sum += edgeBonus
			}
		} else {
			rating := p.Ratings[[2]int{tracks[n-1], i}]
			if rating < 0 {
				return math.Inf(-1)
			}
			sum += p.after(tracks[n-1])[i].Score + ratedBonus*float64(rating)
		}
		if n == len(tracks)-1 && p.library[i].Outro {
			sum += edgeBonus
			target = p.outroTarget(i, target)
		}
		sum -= p.cost(i, target)
		start += p.played(i) - p.Overlap
	}
	return sum
}

// measureDrive ranks the usable tracks by energy and tempo.
func (p *planner) measureDrive() {
	summaries := make([]features.Summary, len(p.usable))
	var tempos []float64
	for n, i := range p.usable {
		summaries[n] = p.library[i].Summary
		if t := summaries[n].Tempo; t != 0 {
			tempos = append(tempos, t)
		}
	}
	tempoRanks := features.Ranks(tempos)
	mixed := features.Energy(summaries)
	known := 0
	for n, s := range summaries {
		tempo := 0.5
		if s.Tempo != 0 {
			tempo = tempoRanks[known]
			known++
		}
		mixed[n] = (1-tempoShare)*mixed[n] + tempoShare*tempo
	}
	p.drive = make([]float64, len(p.library))
	for n, r := range features.Ranks(mixed) {
		p.drive[p.usable[n]] = r
	}
}

// target returns the drive wanted halfway through a track. It rises evenly from 0
// at the start of the mix to 1 at the end.
func (p *planner) target(start, played float64) float64 {
	return min((start+played/2)/p.Length, 1)
}

// outroTarget returns the drive wanted when track i is an outro that ends the mix.
// It may be calmer than the usual target, but not much too calm.
func (p *planner) outroTarget(i int, target float64) float64 {
	return min(max(p.drive[i], landing), max(target, landing))
}

// cost says how much it counts that a track is not at the wanted drive.
func (p *planner) cost(i int, target float64) float64 {
	off := p.drive[i] - target
	return curveCost * off * off
}

func (p *planner) played(i int) float64 {
	if d := p.library[i].Duration; p.Part == 0 || d < p.Part {
		return d
	}
	return p.Part
}

// song returns a number that versions of one song share.
func (p *planner) song(i int) int {
	if s := p.library[i].Song; s != 0 {
		return s
	}
	return -1 - i
}

// after returns the matches for the track that comes after i.
func (p *planner) after(i int) map[int]match.Match {
	if m, ok := p.matches[i]; ok {
		return m
	}
	m := map[int]match.Match{}
	for _, r := range match.Rank(p.items, i, p.Weights) {
		m[r.Index] = r
	}
	p.matches[i] = m
	return m
}
