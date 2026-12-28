package features

import (
	"fmt"
	"math"

	"github.com/stefankn/mixmate/internal/audio"
)

// Key is a musical key. The zero value is C major.
type Key struct {
	Tonic int // semitones above C, 0 to 11
	Minor bool
}

var noteNames = [12]string{"C", "C#", "D", "Eb", "E", "F", "F#", "G", "Ab", "A", "Bb", "B"}

func (k Key) String() string {
	if k.Minor {
		return noteNames[k.Tonic] + " minor"
	}
	return noteNames[k.Tonic] + " major"
}

// ParseKey reads a key as String writes it, such as "F# minor".
func ParseKey(s string) (Key, error) {
	for tonic := range noteNames {
		for _, minor := range []bool{false, true} {
			if k := (Key{tonic, minor}); k.String() == s {
				return k, nil
			}
		}
	}
	return Key{}, fmt.Errorf("unknown key %q", s)
}

// Camelot returns the code DJs use, such as 8A for A minor.
func (k Key) Camelot() string {
	tonic, letter := k.Tonic, "B"
	if k.Minor {
		tonic, letter = k.Tonic+3, "A" // same number as the relative major
	}
	return fmt.Sprintf("%d%s", (tonic*7+7)%12+1, letter)
}

// Typical strength of each note in a key, starting at the tonic. These are the
// "edma" templates, derived from electronic dance music by Faraldo et al.,
// "Key Estimation in Electronic Dance Music" (2016).
var (
	majorTemplate = [12]float64{1.00, 0.29, 0.50, 0.40, 0.60, 0.56, 0.32, 0.80, 0.31, 0.45, 0.42, 0.39}
	minorTemplate = [12]float64{1.00, 0.31, 0.44, 0.58, 0.33, 0.49, 0.29, 0.78, 0.43, 0.29, 0.53, 0.32}
)

// clearGap is a lead over the second-best key that counts as fully certain.
// It is an estimate until it has been checked on more music.
const clearGap = 0.25

func findKey(chroma [][12]float64) (Key, float64) {
	var profile [12]float64
	total := 0.0
	for _, c := range chroma {
		for i, v := range c {
			profile[i] += v
			total += v
		}
	}
	if total == 0 {
		return Key{}, 0
	}
	var best Key
	first, second := math.Inf(-1), math.Inf(-1)
	for tonic := range 12 {
		for _, minor := range []bool{false, true} {
			template := majorTemplate
			if minor {
				template = minorTemplate
			}
			r := correlate(profile, template, tonic)
			if r > first {
				first, second, best = r, first, Key{tonic, minor}
			} else if r > second {
				second = r
			}
		}
	}
	return best, math.Min((first-second)/clearGap, 1)
}

func correlate(profile, template [12]float64, tonic int) float64 {
	var mp, mt float64
	for i := range 12 {
		mp += profile[i] / 12
		mt += template[i] / 12
	}
	var pt, pp, tt float64
	for i := range 12 {
		p, t := profile[(tonic+i)%12]-mp, template[i]-mt
		pt += p * t
		pp += p * p
		tt += t * t
	}
	if pp == 0 {
		return 0
	}
	return pt / math.Sqrt(pp*tt)
}

type spectralPeak struct {
	pitch    float64 // semitones above C, any octave
	strength float64
}

// pitchWeight fades out both ends of the range. High octaves hold more peaks
// per note, so with an abrupt end the notes just below it always look strong.
func pitchWeight(hz float64) float64 {
	const centre = 400
	octaves := math.Log2(hz / centre)
	return math.Exp(-0.5 * octaves * octaves)
}

func (t *Track) measureChroma(m audio.Mono) {
	const lowest, highest = 60.0, 3500.0
	var frames [][]spectralPeak
	spectra(m, 0.37, chromaRate, func(power []float64, binHz float64) {
		var peaks []spectralPeak
		loudest := 0.0
		for i := int(lowest / binHz); i < min(int(highest/binHz), len(power)-1); i++ {
			loudest = math.Max(loudest, power[i])
		}
		// Ignore everything 60 dB below the loudest peak, and near silence.
		floor := math.Max(loudest*1e-6, 1e-9)
		for i := max(1, int(lowest/binHz)); i < min(int(highest/binHz), len(power)-1); i++ {
			if power[i] <= floor || power[i] <= power[i-1] || power[i] < power[i+1] {
				continue
			}
			// A parabola through three points finds the frequency between bins.
			a, b, c := math.Log(power[i-1]+1e-20), math.Log(power[i]), math.Log(power[i+1]+1e-20)
			hz := (float64(i) + 0.5*(a-c)/(a-2*b+c)) * binHz
			peaks = append(peaks, spectralPeak{
				pitch:    12*math.Log2(hz/440) + 9 + 120,
				strength: math.Sqrt(power[i]/loudest) * pitchWeight(hz),
			})
		}
		frames = append(frames, peaks)
	})

	// Recordings are not always tuned to 440 Hz: find the average offset.
	var sin, cos float64
	for _, peaks := range frames {
		for _, p := range peaks {
			s, c := math.Sincos(2 * math.Pi * p.pitch)
			sin += s * p.strength
			cos += c * p.strength
		}
	}
	offset := math.Atan2(sin, cos) / (2 * math.Pi)

	t.chroma = make([][12]float64, len(frames))
	for f, peaks := range frames {
		sum := 0.0
		var c [12]float64
		for _, p := range peaks {
			pitch := p.pitch - offset
			note := math.Round(pitch)
			w := math.Cos(math.Pi * (pitch - note)) // 0 halfway between notes
			c[int(note)%12] += p.strength * w * w
			sum += p.strength * w * w
		}
		if sum > 0 {
			for i := range c {
				t.chroma[f][i] = c[i] / sum
			}
		}
	}
}
