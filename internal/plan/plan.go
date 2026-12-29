// Package plan chooses and orders tracks for a mix that builds up until the end.
// Only an outro, as the last track, may be calmer.
package plan

import (
	"errors"
	"math"
	"runtime"
	"slices"
	"sort"
	"sync"
	"sync/atomic"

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
	badCost    = 1   // for a thumbs down that a fixed track makes unavoidable
	lengthCost = 2   // per mix length too long or too short
	chance     = 0.2 // the most that a variation adds to a transition

	width  = 200 // unfinished plans that are kept at every step
	passes = 10  // the most that a finished plan is gone through to reorder it
)

// ErrTooShort means that not even one song fits in the mix.
var ErrTooShort = errors.New("the mix is too short for one song")

// Track is a track that a plan can use.
type Track struct {
	match.Item
	Duration     float64 // seconds
	Intro, Outro bool    // suits the start or the end of a mix
	Skip         bool    // only used if it is fixed
}

// Options describe the mix to plan.
type Options struct {
	Length  float64 // seconds
	Part    float64 // the most that is played of a song, in seconds; 0 plays all of it
	Overlap float64 // seconds
	Weights match.Weights
	Ratings map[[2]int]int // of the second track after the first: 1 is good, -1 is never used
	// Variation gives another plan for every number. 0 gives the best one.
	Variation uint64
	Fixed     []Fixed // in the order of the mix
}

// Fixed is a track that must be in the mix, at about the same place.
type Fixed struct {
	Index int
	At    float64 // where it starts, from 0 to 1
	Last  bool    // it ends the mix
}

// Step is one track in a plan.
type Step struct {
	Index  int         // position in the library
	Start  float64     // seconds from the start of the mix
	Played float64     // seconds, including overlaps
	Drive  float64     // energy and tempo, ranked from 0 to 1 within the library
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

// Choice is a track that could take a place in a plan. The scores are those of
// the transitions with its neighbours, 0 if there is none.
type Choice struct {
	Index         int
	Before, After float64
}

// state is an unfinished plan.
type state struct {
	tracks []int // positions in the library, in order
	songs  map[int]bool
	fixed  int     // how many fixed tracks it has
	end    float64 // seconds
	score  float64 // sum over the tracks
}

// planner holds what stays the same during one search.
type planner struct {
	Options
	library []Track
	usable  []int // without fixed tracks
	drive   []float64
	scorer  *match.Scorer
	scores  map[int][]float32 // by first and second track, filled when needed
}

func newPlanner(library []Track, o Options) *planner {
	p := &planner{Options: o, library: library, scores: map[int][]float32{}}
	items := make([]match.Item, len(library))
	for i, t := range library {
		items[i] = t.Item
	}
	p.scorer = match.NewScorer(items, o.Weights)
	p.measureDrive()

	fixed := map[int]bool{}
	for _, f := range o.Fixed {
		fixed[p.song(f.Index)] = true
	}
	for i, t := range library {
		// Leave out jingles, whole mixes and other versions of fixed songs.
		if !t.Skip && t.Duration > 2*o.Overlap && t.Duration <= longest && !fixed[p.song(i)] {
			p.usable = append(p.usable, i)
		}
	}
	return p
}

// Make plans a mix. No song is used twice. The same input gives the same plan.
func Make(library []Track, o Options) (Plan, error) {
	if !(o.Length > 0) || math.IsInf(o.Length, 0) || !(o.Overlap >= 0) || !(o.Part >= 0) {
		return Plan{}, errors.New("the length, part and overlap of a mix must be positive")
	}
	if o.Part > 0 && o.Part <= 2*o.Overlap {
		return Plan{}, errors.New("the part of each song must be longer than two overlaps")
	}
	p := newPlanner(library, o)
	if len(p.usable) == 0 && len(o.Fixed) == 0 {
		return Plan{Short: true}, nil
	}
	// The time that each song can add tells how long the mix can be.
	songs := map[int]float64{}
	for _, i := range p.usable {
		songs[p.song(i)] = max(songs[p.song(i)], p.played(i)-o.Overlap)
	}
	possible := o.Overlap
	for _, f := range o.Fixed {
		possible += p.played(f.Index) - o.Overlap
	}
	for _, s := range songs {
		possible += s
	}
	p.Length = min(o.Length, possible)

	best := p.search()
	if len(best) == 0 {
		return Plan{}, ErrTooShort
	}
	p.reorder(best)
	out := p.describe(best)
	// Half a track is the most that a plan normally misses its length by.
	out.Short = o.Length-out.Length > out.Steps[len(out.Steps)-1].Played/2
	return out, nil
}

// Arrange describes a mix with these tracks in this order. The length in the
// options does not matter.
func Arrange(library []Track, tracks []int, o Options) Plan {
	p := newPlanner(library, o)
	p.Length = p.end(tracks)
	return p.describe(tracks)
}

// Choices returns the tracks that could replace the one at position at, best
// first.
func Choices(library []Track, tracks []int, at int, o Options) []Choice {
	p := newPlanner(library, o)
	p.Length = p.end(tracks)
	used := map[int]bool{}
	for _, i := range tracks {
		used[p.song(i)] = true
	}
	start := max(p.end(tracks[:at])-o.Overlap, 0)
	var out []Choice
	values := map[int]float64{}
	for _, i := range p.usable {
		if used[p.song(i)] {
			continue
		}
		c := Choice{Index: i}
		target := p.target(start, p.played(i))
		before := -1
		if at > 0 {
			before = tracks[at-1]
			c.Before = p.score(before, i)
		}
		gain, _ := p.gain(before, i)
		if at < len(tracks)-1 {
			c.After = p.score(i, tracks[at+1])
			next, _ := p.gain(i, tracks[at+1])
			gain += next
		} else if p.library[i].Outro {
			gain += edgeBonus
			target = p.outroTarget(i, target)
		}
		values[i] = gain - p.cost(i, target)
		out = append(out, c)
	}
	sort.SliceStable(out, func(a, b int) bool { return values[out[a].Index] > values[out[b].Index] })
	return out
}

// end returns the length of a mix with these tracks.
func (p *planner) end(tracks []int) float64 {
	end := 0.0
	for n, i := range tracks {
		if n > 0 {
			end -= p.Overlap
		}
		end += p.played(i)
	}
	return end
}

func (p *planner) describe(tracks []int) Plan {
	out := Plan{Length: p.end(tracks)}
	for n, i := range tracks {
		s := Step{Index: i, Played: p.played(i), Drive: p.drive[i]}
		if n > 0 {
			before := out.Steps[n-1]
			s.Start = before.Start + before.Played - p.Overlap
			for _, m := range p.scorer.After(before.Index) {
				if m.Index == i {
					s.Match = m
				}
			}
		}
		s.Target = p.target(s.Start, s.Played)
		if n == len(tracks)-1 && p.library[i].Outro {
			s.Target = p.outroTarget(i, s.Target)
		}
		out.Steps = append(out.Steps, s)
	}
	return out
}

// search builds plans one track at a time and keeps the best ones, so one good
// transition does not force bad ones later.
func (p *planner) search() []int {
	type option struct {
		from       int // position in states
		track      int
		fixed      bool
		end, score float64
	}
	states := []state{{songs: map[int]bool{}}}
	var best, deepest state
	bestValue := math.Inf(-1)
	for len(states) > 0 {
		deepest = states[0]
		var lasts []int
		for _, s := range states {
			if len(s.tracks) > 0 {
				lasts = append(lasts, s.tracks[len(s.tracks)-1])
			}
		}
		p.fill(lasts)
		options := make([]option, 0, width+1) // the best, highest score first
		finished := option{from: -1}
		for n, s := range states {
			before, start := -1, 0.0
			if len(s.tracks) > 0 {
				before, start = s.tracks[len(s.tracks)-1], s.end-p.Overlap
			}
			try := func(i int, fixed bool) {
				gain, allowed := p.gain(before, i)
				if !allowed && !fixed {
					return
				}
				target := p.target(start, p.played(i))
				next := option{n, i, fixed, start + p.played(i), s.score + gain - p.cost(i, target)}
				left := len(p.Fixed) - s.fixed // fixed tracks still to come
				if fixed {
					left--
				}
				if left > 0 || next.end < p.Length {
					at := sort.Search(len(options), func(n int) bool { return options[n].score < next.score })
					if at < width {
						options = slices.Insert(options, at, next)
						options = options[:min(width, len(options))]
					}
				}
				// Fixed tracks are kept, even if the mix gets too long.
				if left > 0 || (math.Abs(next.end-p.Length) > p.played(i)/2 && !(fixed && next.end > p.Length)) {
					return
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
			if s.fixed < len(p.Fixed) {
				f := p.Fixed[s.fixed]
				played := p.played(f.Index)
				due := start >= f.At*p.Length-(played-p.Overlap)/2
				if f.Last { // it can also wait for a better moment
					due = start+played > p.Length
					if !due && start+played >= p.Length-played/2 {
						try(f.Index, true)
					}
				}
				if due {
					try(f.Index, true)
					continue
				}
			}
			for _, i := range p.usable {
				if !s.songs[p.song(i)] {
					try(i, false)
				}
			}
		}
		grow := func(o option) state {
			s := states[o.from]
			songs := map[int]bool{p.song(o.track): true}
			for song := range s.songs {
				songs[song] = true
			}
			fixed := s.fixed
			if o.fixed {
				fixed++
			}
			return state{append(slices.Clone(s.tracks), o.track), songs, fixed, o.end, o.score}
		}
		if finished.from >= 0 {
			best = grow(finished)
		}
		var next []state
		for _, o := range options {
			next = append(next, grow(o))
		}
		states = next
	}
	if best.tracks == nil { // thumbs down left no way to reach the length
		best = deepest
		for _, f := range p.Fixed[best.fixed:] {
			best.tracks = append(best.tracks, f.Index)
		}
	}
	return best.tracks
}

// reorder moves single tracks to a better place, which leaves the length the same.
// The search leaves songs that fit nowhere until last, so without this a mix that
// uses nearly every song ends with its calmest ones. Fixed tracks stay in place.
func (p *planner) reorder(tracks []int) {
	place := map[int]int{} // of the fixed tracks
	for _, f := range p.Fixed {
		place[f.Index] = slices.Index(tracks, f.Index)
	}
	value := p.value(tracks)
	for range passes {
		improved := false
		for from, track := range tracks {
			if _, fixed := place[track]; fixed {
				continue
			}
			rest := slices.Delete(slices.Clone(tracks), from, from+1)
			var better []int
			for to := range tracks {
				moved := slices.Insert(slices.Clone(rest), to, track)
				kept := true
				for i, n := range place {
					kept = kept && moved[n] == i
				}
				if !kept {
					continue
				}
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
	sum, start, before := 0.0, 0.0, -1
	for n, i := range tracks {
		target := p.target(start, p.played(i))
		gain, allowed := p.gain(before, i)
		if !allowed && !p.isFixed(i) {
			return math.Inf(-1)
		}
		sum += gain
		if n == len(tracks)-1 && p.library[i].Outro {
			sum += edgeBonus
			target = p.outroTarget(i, target)
		}
		sum -= p.cost(i, target)
		start += p.played(i) - p.Overlap
		before = i
	}
	return sum
}

func (p *planner) isFixed(i int) bool {
	return slices.ContainsFunc(p.Fixed, func(f Fixed) bool { return f.Index == i })
}

// gain says how good it is to play track i after another, or at the start if
// before is -1. It is not allowed if the user gave it a thumbs down.
func (p *planner) gain(before, i int) (value float64, allowed bool) {
	value = chance * p.random(before, i)
	if before < 0 {
		if p.library[i].Intro {
			value += edgeBonus
		}
		return value, true
	}
	value += p.score(before, i)
	switch rating := p.Ratings[[2]int{before, i}]; {
	case rating > 0:
		value += ratedBonus
	case rating < 0:
		return value - badCost, false
	}
	return value, true
}

// random returns a number from 0 to 1 that is always the same for a transition in
// one variation.
func (p *planner) random(before, i int) float64 {
	if p.Variation == 0 {
		return 0
	}
	x := p.Variation
	for _, v := range []int{before, i} { // the mixing steps of SplitMix64
		x += uint64(v+2) * 0x9e3779b97f4a7c15
		x = (x ^ x>>30) * 0xbf58476d1ce4e5b9
		x = (x ^ x>>27) * 0x94d049bb133111eb
		x ^= x >> 31
	}
	return float64(x>>11) / (1 << 53)
}

// measureDrive ranks the tracks by energy and tempo.
func (p *planner) measureDrive() {
	summaries := make([]features.Summary, len(p.library))
	var tempos []float64
	for i, t := range p.library {
		summaries[i] = t.Summary
		if t.Tempo != 0 {
			tempos = append(tempos, t.Tempo)
		}
	}
	tempoRanks := features.Ranks(tempos)
	mixed := features.Energy(summaries)
	known := 0
	for i, s := range summaries {
		tempo := 0.5
		if s.Tempo != 0 {
			tempo = tempoRanks[known]
			known++
		}
		mixed[i] = (1-tempoShare)*mixed[i] + tempoShare*tempo
	}
	p.drive = features.Ranks(mixed)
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

// score returns the match score of the second track after the first.
func (p *planner) score(first, second int) float64 {
	if _, ok := p.scores[first]; !ok {
		p.fill([]int{first})
	}
	return float64(p.scores[first][second])
}

// fill calculates the scores of all tracks after these, on all processor cores,
// because it takes nearly all the time of a search.
func (p *planner) fill(firsts []int) {
	var todo []int
	for _, i := range firsts {
		if _, ok := p.scores[i]; !ok {
			p.scores[i] = make([]float32, len(p.library))
			todo = append(todo, i)
		}
	}
	var next atomic.Int64
	var wait sync.WaitGroup
	for range min(runtime.NumCPU(), len(todo)) {
		wait.Go(func() {
			for n := int(next.Add(1)) - 1; n < len(todo); n = int(next.Add(1)) - 1 {
				row := p.scores[todo[n]]
				for _, m := range p.scorer.After(todo[n]) {
					row[m.Index] = float32(m.Score)
				}
			}
		})
	}
	wait.Wait()
}
