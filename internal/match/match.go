// Package match ranks the tracks that could follow or blend with another.
package match

import (
	"fmt"
	"math"
	"sort"

	"github.com/stefankn/mixmate/internal/embed"
	"github.com/stefankn/mixmate/internal/features"
)

// Item is a track or section to compare.
type Item struct {
	features.Summary
	Embedding []float32
	Song      int // versions of one song share a number; 0 if unknown
}

// Weights say how much each part counts. They need not add up to 1.
type Weights struct{ Sound, Key, Tempo, Energy float64 }

// DefaultWeights is a starting point, to be tuned by ear.
var DefaultWeights = Weights{Sound: 0.45, Key: 0.25, Tempo: 0.15, Energy: 0.15}

// Match is one candidate. Scores run from 0 to 1.
type Match struct {
	Index                     int // position in the library
	Score                     float64
	Sound, Key, Tempo, Energy float64
	Similarity                float64 // cosine; not a percentage
	Stretch                   float64 // 0.05 is 5%
	from, to                  float64 // tempos
	factor                    float64 // the candidate counts at this multiple of its tempo
	Shift                     int     // semitones to move the candidate for the key score
}

// easyStretch is the most that is described as a blend. It does not affect the
// score and never hides a match: tempo changes at a transition are normal.
const easyStretch = 0.08

// Blends reports whether the tempos are close enough to mix without a clear
// tempo change. It is false if a tempo is unknown.
func (m Match) Blends() bool {
	return m.from != 0 && m.to != 0 && m.Stretch <= easyStretch
}

// Tempos returns the tempo of the query and that of the candidate, which counts
// at factor times its own tempo. A tempo is 0 if it is unknown.
func (m Match) Tempos() (from, to, factor float64) {
	return m.from, m.to * m.factor, m.factor
}

// Transition describes how the tempos meet.
func (m Match) Transition() string {
	if m.from == 0 || m.to == 0 {
		return "tempo unknown"
	}
	at := ""
	switch m.factor {
	case 0.5:
		at = fmt.Sprintf(" (half of %.1f)", m.to)
	case 2:
		at = fmt.Sprintf(" (double of %.1f)", m.to)
	}
	kind := "tempo change"
	if m.Blends() {
		kind = "blend"
	}
	return fmt.Sprintf("%s, %.0f%%: %.1f to %.1f BPM%s", kind, 100*m.Stretch, m.from, m.to*m.factor, at)
}

// Scorer compares the tracks of one library.
type Scorer struct {
	library []Item
	weights Weights
	energy  []float64
}

// NewScorer prepares a library, so that scoring many tracks is quick.
func NewScorer(library []Item, w Weights) *Scorer {
	summaries := make([]features.Summary, len(library))
	for i, it := range library {
		summaries[i] = it.Summary
	}
	return &Scorer{library, w, features.Energy(summaries)}
}

// After scores the rest of the library against item query, in the order of the
// library. It leaves out other versions of the same song.
func (s *Scorer) After(query int) []Match {
	q, w := s.library[query], s.weights
	out := make([]Match, 0, len(s.library))
	similarity := make([]float64, 0, len(s.library))
	for i, it := range s.library {
		if i == query || (it.Song != 0 && it.Song == q.Song) {
			continue
		}
		m := Match{Index: i, Similarity: embed.Dot(q.Embedding, it.Embedding), from: q.Tempo, to: it.Tempo}
		m.Tempo, m.Stretch, m.factor = tempoScore(q.Tempo, it.Tempo)
		m.Key, m.Shift = keyScore(q.Summary, it.Summary)
		m.Energy = 1 - math.Abs(s.energy[query]-s.energy[i])
		out = append(out, m)
		similarity = append(similarity, m.Similarity)
	}
	total := w.Sound + w.Key + w.Tempo + w.Energy
	for i, r := range features.Ranks(similarity) {
		m := &out[i]
		m.Sound = r
		if total > 0 {
			m.Score = (w.Sound*m.Sound + w.Key*m.Key + w.Tempo*m.Tempo + w.Energy*m.Energy) / total
		}
	}
	return out
}

// Rank scores the rest of the library against item query, best first. It leaves
// out other versions of the same song, and keeps only the best version of each
// match.
func Rank(library []Item, query int, w Weights) []Match {
	out := NewScorer(library, w).After(query)
	sort.SliceStable(out, func(a, b int) bool { return out[a].Score > out[b].Score })

	seen := map[int]bool{}
	best := out[:0]
	for _, m := range out {
		song := library[m.Index].Song
		if song != 0 && seen[song] {
			continue
		}
		seen[song] = true
		best = append(best, m)
	}
	return best
}

// tempoScore uses the smallest stretch at normal, half or double tempo. The
// score falls smoothly: 0.78 at 8%, 0.44 at 17% and 0.25 at 26%.
func tempoScore(a, b float64) (score, stretch, factor float64) {
	if a == 0 || b == 0 {
		return 0.5, 0, 1
	}
	stretch = math.Inf(1)
	for _, f := range []float64{1, 0.5, 2} {
		r := b * f / a
		if d := math.Max(r, 1/r) - 1; d < stretch {
			stretch, factor = d, f
		}
	}
	x := stretch / 0.15
	return 1 / (1 + x*x), stretch, factor
}

// Score by number of steps on the Camelot wheel.
var keySteps = [...]float64{1, 0.8, 0.5, 0.25, 0.1, 0, 0, 0}

const (
	// shiftPenalty is the cost of moving one track by a semitone.
	shiftPenalty = 0.15
	// A shift must gain at least this much after the penalty to be worth it.
	shiftGain = 0.1
	// Below this confidence a shift would be a guess, so none is tried.
	shiftSure = 0.2
)

// keyScore also tries the candidate one semitone up and down. An uncertain key
// moves the score towards neutral, so key alone never rules a track out.
func keyScore(a, b features.Summary) (score float64, shift int) {
	score = keySteps[wheelSteps(a.Key, b.Key)]
	sure := math.Min(a.KeyConfidence, b.KeyConfidence)
	best := score + shiftGain
	for _, s := range []int{1, -1} {
		if sure < shiftSure {
			break
		}
		moved := features.Key{Tonic: (b.Key.Tonic + s + 12) % 12, Minor: b.Key.Minor}
		if v := keySteps[wheelSteps(a.Key, moved)] - shiftPenalty; v >= best {
			best, score, shift = v, v, s
		}
	}
	return sure*score + (1-sure)*0.5, shift
}

// wheelSteps counts steps around the wheel, plus one between major and minor.
func wheelSteps(a, b features.Key) int {
	number := func(k features.Key) int {
		if k.Minor {
			return (k.Tonic + 3) * 7 % 12
		}
		return k.Tonic * 7 % 12
	}
	d := (number(a) - number(b) + 12) % 12
	d = min(d, 12-d)
	if a.Minor != b.Minor {
		d++
	}
	return d
}
