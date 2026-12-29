package main

import (
	"math"
	"testing"

	"github.com/stefankn/mixmate/internal/audio"
	"github.com/stefankn/mixmate/internal/embed"
	"github.com/stefankn/mixmate/internal/features"
)

func TestLine(t *testing.T) {
	spans := []features.VocalSpan{{Start: 0, End: 5, Level: features.NoVocals},
		{Start: 5, End: 15, Level: features.Vocals}, {Start: 15, End: 21, Level: features.MaybeVocals}}
	if got := line(spans); got != ".##+" {
		t.Errorf("got %q", got)
	}
}

func TestCompare(t *testing.T) {
	truth := []bool{true, true, true, false, false, false, false, false}
	got := compare(truth, []float32{1, 1, 1, 1, 0, 0, 0, 0})
	const s = embed.PatchSeconds
	if want := [2][3]float64{{4 * s, 0, s}, {0, 0, 3 * s}}; got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestSung(t *testing.T) {
	const rate = 1000
	m := audio.Mono{Rate: rate, Samples: make([]float32, 20*rate)}
	for i := range m.Samples {
		m.Samples[i] = float32(math.Sin(float64(i)))
		if i < 10*rate {
			m.Samples[i] *= 0.001 // what a separation leaves behind
		}
	}
	got := sung(m, 18)
	if got[2] || !got[15] {
		t.Errorf("soft part %v, loud part %v", got[2], got[15])
	}
}
