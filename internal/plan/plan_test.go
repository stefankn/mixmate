package plan

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/stefankn/mixmate/internal/features"
	"github.com/stefankn/mixmate/internal/match"
)

// songs makes a library of different songs of 200 seconds that run from calm and
// slow to energetic and fast. They all sound the same.
func songs(n int) []Track {
	out := make([]Track, n)
	for i := range out {
		v := float64(i)
		out[i] = Track{Duration: 200, Item: match.Item{
			Song: i + 1, Embedding: []float32{1, 0},
			Summary: features.Summary{Tempo: 90 + v, Loudness: v, Brightness: v, Onsets: v},
		}}
	}
	rand.New(rand.NewPCG(1, 2)).Shuffle(n, func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

func options(length float64) Options {
	return Options{Length: length, Overlap: 20, Weights: match.DefaultWeights}
}

func mustMake(t *testing.T, library []Track, o Options) Plan {
	t.Helper()
	p, err := Make(library, o)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[int]bool{}
	for n, s := range p.Steps {
		song := library[s.Index].Song
		if seen[song] {
			t.Errorf("song %d is used twice", song)
		}
		seen[song] = true
		if n > 0 {
			if before := p.Steps[n-1]; s.Start != before.Start+before.Played-o.Overlap {
				t.Errorf("track %d starts at %g", n+1, s.Start)
			}
		}
	}
	if len(p.Steps) > 0 {
		if last := p.Steps[len(p.Steps)-1]; last.Start+last.Played != p.Length {
			t.Errorf("the length is %g but the last track ends at %g", p.Length, last.Start+last.Played)
		}
	}
	return p
}

func TestMixBuildsUpUntilTheEnd(t *testing.T) {
	library := songs(60)
	o := options(3600)
	p := mustMake(t, library, o)
	if p.Short || math.Abs(p.Length-o.Length) > 100 {
		t.Errorf("got %g seconds, short %v", p.Length, p.Short)
	}
	for n, s := range p.Steps {
		if n > 0 && s.Drive < p.Steps[n-1].Drive-0.1 {
			t.Errorf("track %d falls from %g to %g", n+1, p.Steps[n-1].Drive, s.Drive)
		}
	}
	first, last := p.Steps[0], p.Steps[len(p.Steps)-1]
	if first.Drive > 0.2 || last.Drive < 0.8 {
		t.Errorf("starts at %g and ends at %g", first.Drive, last.Drive)
	}
	if again := mustMake(t, library, o); !reflect.DeepEqual(p, again) {
		t.Error("the same input gave another plan")
	}
}

func TestUsingEverySongStillBuildsUp(t *testing.T) {
	library := songs(40)
	r := rand.New(rand.NewPCG(3, 4))
	for i := range library { // sounds and tempos that do not follow the energy
		a := r.Float64() * math.Pi / 2
		library[i].Embedding = []float32{float32(math.Cos(a)), float32(math.Sin(a))}
		library[i].Tempo = 80 + 60*r.Float64()
	}
	p := mustMake(t, library, options(1e5))
	if len(p.Steps) != 40 || !p.Short {
		t.Fatalf("got %d songs, short %v", len(p.Steps), p.Short)
	}
	for n, s := range p.Steps[30:] {
		if s.Drive < 0.5 {
			t.Errorf("track %d has a drive of %g", n+31, s.Drive)
		}
	}
}

func TestMegamixPlaysParts(t *testing.T) {
	o := options(1800)
	o.Part, o.Overlap = 90, 15
	p := mustMake(t, songs(60), o)
	if len(p.Steps) != 24 {
		t.Errorf("got %d songs", len(p.Steps))
	}
	for _, s := range p.Steps {
		if s.Played != 90 {
			t.Errorf("plays %g seconds", s.Played)
		}
	}
}

func TestIntroAndOutro(t *testing.T) {
	library := songs(60)
	o := options(1800)
	plain := mustMake(t, library, o)
	mark := func(near float64, used int, set func(*Track)) int {
		best, distance := 0, math.Inf(1)
		for i, tr := range library {
			if d := math.Abs(tr.Loudness/59 - near); i != used && d < distance {
				best, distance = i, d
			}
		}
		set(&library[best])
		return best
	}
	intro := mark(0.15, plain.Steps[0].Index, func(t *Track) { t.Intro = true })
	outro := mark(0.5, plain.Steps[len(plain.Steps)-1].Index, func(t *Track) { t.Outro = true })
	p := mustMake(t, library, o)
	if p.Steps[0].Index != intro || p.Steps[len(p.Steps)-1].Index != outro {
		t.Errorf("starts with %d and ends with %d, want %d and %d", p.Steps[0].Index, p.Steps[len(p.Steps)-1].Index, intro, outro)
	}

	// Only the outro is calmer.
	if before := p.Steps[len(p.Steps)-2]; before.Drive < 0.75 {
		t.Errorf("the track before the outro has a drive of %g", before.Drive)
	}

	// An outro that is far too calm is not worth it.
	library[outro].Outro = false
	calm := mark(0, -1, func(t *Track) { t.Outro = true })
	p = mustMake(t, library, o)
	if p.Steps[len(p.Steps)-1].Index == calm {
		t.Error("ends with an outro that does not fit")
	}
}

func TestRatings(t *testing.T) {
	library := songs(3)
	o := options(560) // all three songs
	p := mustMake(t, library, o)
	if len(p.Steps) != 3 {
		t.Fatalf("got %d songs", len(p.Steps))
	}
	bad := [2]int{p.Steps[0].Index, p.Steps[1].Index}
	o.Ratings = map[[2]int]int{bad: -1}
	p = mustMake(t, library, o)
	for n := 1; n < len(p.Steps); n++ {
		if [2]int{p.Steps[n-1].Index, p.Steps[n].Index} == bad {
			t.Error("uses a transition with a thumbs down")
		}
	}
	// Without any allowed transition, one song is left.
	for i := range library {
		for j := range library {
			o.Ratings[[2]int{i, j}] = -1
		}
	}
	if p = mustMake(t, library, o); len(p.Steps) != 1 || !p.Short {
		t.Errorf("got %d songs, short %v", len(p.Steps), p.Short)
	}
}

func TestSmallLibraries(t *testing.T) {
	versions := songs(5)
	versions = append(versions, versions...) // two versions of each song
	jingle, set := songs(1)[0], songs(1)[0]
	jingle.Duration, set.Duration = 20, 3600
	for name, c := range map[string]struct {
		library []Track
		want    int
	}{
		"empty":               {nil, 0},
		"one":                 {songs(1), 1},
		"few":                 {songs(5), 5},
		"versions":            {versions, 5},
		"jingle and full set": {[]Track{jingle, set}, 0},
	} {
		p := mustMake(t, c.library, options(3600))
		if len(p.Steps) != c.want || !p.Short {
			t.Errorf("%s: got %d songs, short %v", name, len(p.Steps), p.Short)
		}
	}
}

func TestWrongOptions(t *testing.T) {
	for _, o := range []Options{
		{Length: 0}, {Length: -1}, {Length: math.NaN()}, {Length: math.Inf(1)},
		{Length: 600, Overlap: -1}, {Length: 600, Part: -1}, {Length: 600, Part: 30, Overlap: 15},
		{Length: 10, Overlap: 5}, // no song is this short
	} {
		if p, err := Make(songs(5), o); err == nil {
			t.Errorf("%s was accepted: %d songs", fmt.Sprintf("%+v", o), len(p.Steps))
		}
	}
}

func TestFixedTracksStay(t *testing.T) {
	library := songs(60)
	library[7].Skip = true // still used, because it is fixed
	for name, part := range map[string]float64{"whole songs": 0, "parts": 90} {
		o := options(1800)
		o.Part = part
		p := mustMake(t, library, o)
		last := len(p.Steps) - 1
		for _, n := range []int{0, 3, 4, last} {
			i := p.Steps[n].Index
			if n == 4 {
				i = 7
			}
			o.Fixed = append(o.Fixed, Fixed{Index: i, At: p.Steps[n].Start / p.Length, Last: n == last})
		}
		for o.Variation = range uint64(4) {
			p = mustMake(t, library, o)
			for k, n := range []int{0, 3, 4, len(p.Steps) - 1} {
				if p.Steps[n].Index != o.Fixed[k].Index {
					t.Errorf("%s, variation %d: a fixed track is not at %d", name, o.Variation, n+1)
				}
			}
		}
		// Fixed tracks are kept in a mix that is too short for them.
		o.Length = 200
		if p = mustMake(t, library, o); len(p.Steps) != 4 || p.Short {
			t.Errorf("%s: got %d songs in a short mix", name, len(p.Steps))
		}
	}
}

func TestFixedTracksWithoutAllowedTransitions(t *testing.T) {
	library := songs(4)
	o := options(720)
	o.Fixed = []Fixed{{Index: 2, At: 0.5}, {Index: 1, At: 0.7, Last: true}}
	o.Ratings = map[[2]int]int{}
	for i := range library {
		for j := range library {
			o.Ratings[[2]int{i, j}] = -1
		}
	}
	p := mustMake(t, library, o)
	if n := len(p.Steps); n < 2 || p.Steps[n-1].Index != 1 || p.Steps[n-2].Index != 2 {
		t.Errorf("got %+v", p.Steps)
	}
}

func TestVariation(t *testing.T) {
	library := songs(60)
	o := options(1800)
	first := mustMake(t, library, o)
	o.Variation = 1
	second := mustMake(t, library, o)
	if reflect.DeepEqual(first, second) {
		t.Error("another variation gave the same plan")
	}
	if !reflect.DeepEqual(second, mustMake(t, library, o)) {
		t.Error("the same variation gave another plan")
	}
}

func TestArrangeAndChoices(t *testing.T) {
	library := songs(60)
	library[5].Skip = true
	o := options(1800)
	made := mustMake(t, library, o)
	var tracks []int
	for _, s := range made.Steps {
		tracks = append(tracks, s.Index)
	}
	p := Arrange(library, tracks, o)
	if p.Length != made.Length || !reflect.DeepEqual(p.Steps[3].Match, made.Steps[3].Match) {
		t.Errorf("got %+v", p)
	}
	if p := Arrange(library, nil, o); len(p.Steps) != 0 || p.Length != 0 {
		t.Errorf("an empty mix gave %+v", p)
	}
	for at := range tracks {
		choices := Choices(library, tracks, at, o)
		if len(choices) != 60-len(tracks)-1 {
			t.Errorf("%d choices", len(choices))
		}
		for _, c := range choices {
			if c.Index == 5 || (c.Before == 0) != (at == 0) || (c.After == 0) != (at == len(tracks)-1) {
				t.Errorf("at %d: got %+v", at, c)
			}
		}
	}
	if best := Choices(library, tracks, 4, o)[0]; math.Abs(library[best.Index].Loudness-library[tracks[4]].Loudness) > 10 {
		t.Error("the best choice does not fit the build-up")
	}
}

func BenchmarkMake(b *testing.B) {
	for _, n := range []int{100, 1000, 3000} {
		library := songs(n)
		r := rand.New(rand.NewPCG(5, 6))
		for i := range library {
			library[i].Embedding = make([]float32, 1280)
			for j := range library[i].Embedding {
				library[i].Embedding[j] = r.Float32()
			}
		}
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			for b.Loop() {
				if _, err := Make(library, options(3600)); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
