package features

import (
	"encoding/json"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/stefankn/mixmate/internal/audio"
)

const rate = 44100

func clicks(bpm float64, seconds int) audio.Mono {
	rng := rand.New(rand.NewSource(1))
	s := make([]float32, seconds*rate)
	for i := range s {
		beat := math.Mod(float64(i)/rate, 60/bpm)
		s[i] = float32(0.5*math.Exp(-beat*30)*rng.NormFloat64()*0.5 + 0.001*rng.NormFloat64())
	}
	return audio.Mono{Samples: s, Rate: rate}
}

// chords plays triads, given as root and minor flag, for a second each.
func chords(progression []Key, seconds int, tuning float64) audio.Mono {
	const rate = 11025 // plenty for these tones, and fast
	s := make([]float32, seconds*rate)
	for i := range s {
		t := float64(i) / rate
		k := progression[int(t)%len(progression)]
		third := 4
		if k.Minor {
			third = 3
		}
		for _, n := range []int{k.Tonic, k.Tonic + third, k.Tonic + 7, k.Tonic - 12} {
			hz := tuning * math.Pow(2, float64(n-9)/12)
			for h := 1.0; h <= 4; h++ {
				s[i] += float32(0.08 / h * math.Sin(2*math.Pi*hz*h*t))
			}
		}
	}
	return audio.Mono{Samples: s, Rate: rate}
}

func TestTempo(t *testing.T) {
	for _, bpm := range []float64{75, 93.5, 120, 128, 140.2, 160} {
		s := Analyze(clicks(bpm, 40)).Whole()
		if math.Abs(s.Tempo-bpm) > 0.1 || s.TempoConfidence < 0.5 {
			t.Errorf("%g BPM: got %g with confidence %.2f", bpm, s.Tempo, s.TempoConfidence)
		}
	}
}

func TestKey(t *testing.T) {
	for tonic := range 12 {
		major := []Key{{tonic, false}, {(tonic + 5) % 12, false}, {(tonic + 7) % 12, false}, {tonic, false}}
		minor := []Key{{tonic, true}, {(tonic + 5) % 12, true}, {(tonic + 7) % 12, true}, {tonic, true}}
		for _, p := range [][]Key{major, minor} {
			// 447 Hz is about a quarter of a semitone sharp.
			for _, tuning := range []float64{440, 447} {
				if got := Analyze(chords(p, 8, tuning)).Whole().Key; got != p[0] {
					t.Errorf("tuned to %g: got %s, want %s", tuning, got, p[0])
				}
			}
		}
	}
}

// TestNoiseFavoursNoNote guards against a built-in lean towards some keys.
func TestNoiseFavoursNoNote(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	m := audio.Mono{Samples: make([]float32, 30*11025), Rate: 11025}
	for i := range m.Samples {
		m.Samples[i] = float32(0.1 * rng.NormFloat64())
	}
	tr := &Track{}
	tr.measureChroma(m)
	var profile [12]float64
	for _, c := range tr.chroma {
		for i, v := range c {
			profile[i] += v
		}
	}
	lo, hi := math.Inf(1), 0.0
	for _, v := range profile {
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	if hi/lo > 1.1 {
		t.Errorf("strongest note is %.2f times the weakest", hi/lo)
	}
}

func TestCamelot(t *testing.T) {
	for want, k := range map[string]Key{
		"8B": {0, false}, "8A": {9, true}, "9B": {7, false}, "7B": {5, false},
		"4A": {5, true}, "1A": {8, true}, "1B": {11, false}, "12A": {1, true},
	} {
		if got := k.Camelot(); got != want {
			t.Errorf("%s: got %s, want %s", k, got, want)
		}
	}
}

func TestBetweenUsesOnlyThatPart(t *testing.T) {
	m := clicks(100, 30)
	m.Samples = append(m.Samples, clicks(140, 30).Samples...)
	tr := Analyze(m)
	if a, b := tr.Between(0, 30).Tempo, tr.Between(30, 60).Tempo; math.Abs(a-100) > 0.2 || math.Abs(b-140) > 0.2 {
		t.Errorf("got %g and %g, want 100 and 140", a, b)
	}
}

func TestSilenceAndShortAudio(t *testing.T) {
	for name, m := range map[string]audio.Mono{
		"silence": {Samples: make([]float32, 20*rate), Rate: rate},
		"short":   {Samples: make([]float32, 100), Rate: rate},
		"empty":   {Rate: rate},
	} {
		s := Analyze(m).Whole()
		if s.Tempo != 0 || s.TempoConfidence != 0 || s.KeyConfidence != 0 || s.Onsets != 0 {
			t.Errorf("%s: got %+v", name, s)
		}
		for _, v := range []float64{s.Loudness, s.Brightness} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Errorf("%s: got %+v", name, s)
			}
		}
	}
}

func TestEnergy(t *testing.T) {
	got := Energy([]Summary{
		{Loudness: -20, Brightness: 9, Onsets: 1},
		{Loudness: -10, Brightness: 11, Onsets: 5},
		{Loudness: -15, Brightness: 10, Onsets: 3},
	})
	for i, want := range []float64{0, 1, 0.5} {
		if math.Abs(got[i]-want) > 1e-9 {
			t.Errorf("item %d: got %g, want %g", i, got[i], want)
		}
	}
}

// TestAgainstEssentia prints both opinions on real music. Neither is the
// truth, so only a confident tempo that differs by more than an octave fails.
func TestAgainstEssentia(t *testing.T) {
	const root = "../../testdata/"
	data, err := os.ReadFile(root + "reference/local/features.json")
	if os.IsNotExist(err) {
		t.Skip("no reference; run tools/reference/features.py")
	}
	var refs []struct {
		Track         string
		BPM           float64
		BPMConfidence float64 `json:"bpm_confidence"`
		Keys          map[string]struct{ Key string }
	}
	if err != nil || json.Unmarshal(data, &refs) != nil {
		t.Fatal("cannot read features.json")
	}
	for _, r := range refs {
		t.Run(r.Track, func(t *testing.T) {
			t.Parallel()
			m, err := audio.Decode(filepath.Join(root, "tracks", r.Track))
			if err != nil {
				t.Fatal(err)
			}
			s := Analyze(m).Whole()
			octaves := math.Abs(math.Log2(s.Tempo / r.BPM))
			if off := math.Abs(octaves - math.Round(octaves)); r.BPMConfidence > 2.5 && off > 0.015 {
				t.Errorf("tempo %.2f, Essentia %.2f", s.Tempo, r.BPM)
			}
			t.Logf("%6.2f BPM (%.2f) | Essentia %6.2f (%.1f) || %-8s %-3s (%.2f) | Essentia %s / %s / %s || %.1f dB, bright %.2f, onsets %.1f",
				s.Tempo, s.TempoConfidence, r.BPM, r.BPMConfidence, s.Key, s.Key.Camelot(), s.KeyConfidence,
				r.Keys["edma"].Key, r.Keys["bgate"].Key, r.Keys["temperley"].Key, s.Loudness, s.Brightness, s.Onsets)
		})
	}
}

func TestParseKey(t *testing.T) {
	seen := map[string]bool{}
	for tonic := range 12 {
		for _, minor := range []bool{false, true} {
			k := Key{tonic, minor}
			if got, err := ParseKey(k.String()); err != nil || got != k {
				t.Errorf("%s: got %v, %v", k, got, err)
			}
			seen[k.Camelot()] = true
		}
	}
	if len(seen) != 24 {
		t.Errorf("got %d Camelot codes", len(seen))
	}
	if _, err := ParseKey("H major"); err == nil {
		t.Error("accepted H major")
	}
}

// curve makes a track of 100 values at a steady level, after changing it.
func curve(change func(c Curve)) Curve {
	c := Curve{make([]float32, 100), make([]float32, 100), make([]float32, 100)}
	for i := range 100 {
		c.Loudness[i], c.Bass[i], c.Beat[i] = -10, -15, 0.5
	}
	change(c)
	return c
}

func TestIntroAndOutro(t *testing.T) {
	for _, c := range []struct {
		name         string
		curve        Curve
		intro, outro Edge
	}{
		{"steady", curve(func(Curve) {}), Edge{}, Edge{}},
		{"quiet start, beat from 0:12", curve(func(c Curve) {
			for i := range 15 {
				c.Loudness[i] = -22
				if i < 6 {
					c.Beat[i] = 0.1
				}
			}
		}), Edge{Seconds: 30, Quieter: 12, Beat: 12}, Edge{}},
		{"short quiet start", curve(func(c Curve) {
			for i := range 5 {
				c.Loudness[i] = -22
			}
		}), Edge{}, Edge{}},
		{"calm end", curve(func(c Curve) {
			for i := 88; i < 100; i++ {
				c.Loudness[i], c.Beat[i] = -18, 0.1
			}
		}), Edge{}, Edge{Seconds: 24, Quieter: 8}},
		{"fade-out", curve(func(c Curve) {
			for i := 85; i < 100; i++ {
				c.Loudness[i] -= float32(i-84) * 2
				c.Bass[i] -= float32(i-84) * 2
			}
		}), Edge{}, Edge{}},
		{"too short", Curve{Loudness: []float32{-20}, Bass: []float32{-20}, Beat: []float32{0}}, Edge{}, Edge{}},
		{"empty", Curve{}, Edge{}, Edge{}},
	} {
		if got := c.curve.Intro(); got != c.intro {
			t.Errorf("%s: intro is %+v, want %+v", c.name, got, c.intro)
		}
		if got := c.curve.Outro(); got != c.outro {
			t.Errorf("%s: outro is %+v, want %+v", c.name, got, c.outro)
		}
	}
}

func TestBeatIgnoresVolume(t *testing.T) {
	loud := clicks(120, 20)
	soft := audio.Mono{Rate: loud.Rate, Samples: append([]float32(nil), loud.Samples...)}
	for i := range soft.Samples {
		soft.Samples[i] /= 10
	}
	a, b := Analyze(loud).Curve(), Analyze(soft).Curve()
	if len(a.Beat) != 10 {
		t.Fatalf("got %d values", len(a.Beat))
	}
	for i := range a.Beat {
		if a.Beat[i] == 0 || math.Abs(float64(b.Beat[i]/a.Beat[i])-1) > 0.05 || math.Abs(float64(a.Loudness[i]-b.Loudness[i])-20) > 0.1 {
			t.Errorf("at %d: beat %.3f and %.3f, loudness %.1f and %.1f", i, a.Beat[i], b.Beat[i], a.Loudness[i], b.Loudness[i])
		}
	}
}
