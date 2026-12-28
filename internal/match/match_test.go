package match

import (
	"math"
	"testing"

	"github.com/stefankn/mixmate/internal/features"
)

func TestTempoScore(t *testing.T) {
	for _, c := range []struct{ a, b, score, stretch float64 }{
		{120, 120, 1, 0},
		{140, 70, 1, 0},
		{100, 108, 0.78, 0.08},
		{82.5, 104.03, 0.25, 0.26}, // a known good pair that must stay visible
		{104.03, 82.5, 0.25, 0.26},
		{150.28, 87.98, 0.43, 0.17}, // another
		{0, 120, 0.5, 0},
	} {
		score, stretch, _ := tempoScore(c.a, c.b)
		if math.Abs(score-c.score) > 0.01 || math.Abs(stretch-c.stretch) > 0.005 {
			t.Errorf("%g and %g: got %.3f, %.3f", c.a, c.b, score, stretch)
		}
	}
}

func TestKeyScore(t *testing.T) {
	key := func(tonic int, minor bool, sure float64) features.Summary {
		return features.Summary{Key: features.Key{Tonic: tonic, Minor: minor}, KeyConfidence: sure}
	}
	c := key(0, false, 1)
	for _, tc := range []struct {
		name  string
		b     features.Summary
		score float64
		shift int
	}{
		{"same", c, 1, 0},
		{"relative minor", key(9, true, 1), 0.8, 0},
		{"fifth", key(7, false, 1), 0.8, 0},
		{"fourth", key(5, false, 1), 0.8, 0},
		{"semitone above", key(1, false, 1), 0.85, -1},
		{"semitone below", key(11, false, 1), 0.85, 1},
		{"third, a fourth after a shift", key(4, false, 1), 0.65, 1},
		{"semitone above, but uncertain", key(1, false, 0.1), 0.45, 0},
		{"uncertain", key(0, false, 0), 0.5, 0},
	} {
		if score, shift := keyScore(c, tc.b); math.Abs(score-tc.score) > 1e-9 || shift != tc.shift {
			t.Errorf("%s: got %.2f with shift %d", tc.name, score, shift)
		}
	}
}

func TestRank(t *testing.T) {
	item := func(tempo float64, x, y float32) Item {
		return Item{Summary: features.Summary{Tempo: tempo, KeyConfidence: 1}, Embedding: []float32{x, y}}
	}
	library := []Item{item(120, 1, 0), item(170, 0, 1), item(121, 1, 0), item(160, 0.8, 0.6)}
	got := Rank(library, 0, DefaultWeights)
	if len(got) != 3 || got[0].Index != 2 || got[1].Index != 3 || got[2].Index != 1 {
		t.Fatalf("got %+v", got)
	}
	if s := got[0].Transition(); s != "blend, 1%: 120.0 to 121.0 BPM" {
		t.Error(s)
	}
	if s := got[1].Transition(); s != "tempo change, 33%: 120.0 to 160.0 BPM" {
		t.Error(s)
	}
	half := []Item{item(80, 1, 0), item(150.4, 1, 0)}
	if s := Rank(half, 0, DefaultWeights)[0].Transition(); s != "blend, 6%: 80.0 to 75.2 BPM (half of 150.4)" {
		t.Error(s)
	}
	if one := Rank(library[:1], 0, DefaultWeights); len(one) != 0 {
		t.Errorf("a library of one matched %+v", one)
	}
}

func TestRankGroupsVersions(t *testing.T) {
	item := func(song int, x, y float32) Item {
		return Item{Summary: features.Summary{Tempo: 120}, Embedding: []float32{x, y}, Song: song}
	}
	library := []Item{item(1, 1, 0), item(1, 1, 0), item(2, 0.6, 0.8), item(2, 0.8, 0.6), item(3, 0, 1)}
	got := Rank(library, 0, DefaultWeights)
	if len(got) != 2 || got[0].Index != 3 || got[1].Index != 4 {
		t.Errorf("got %+v", got)
	}
}
