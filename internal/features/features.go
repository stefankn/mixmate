// Package features measures tempo, key and energy.
package features

import (
	"math"
	"math/cmplx"

	"gonum.org/v1/gonum/dsp/fourier"

	"github.com/stefankn/mixmate/internal/audio"
)

const (
	onsetRate  = 100 // onset envelope values per second
	chromaRate = 10  // pitch profiles per second
	melBands   = 40
)

// Summary describes a track or a part of it. A confidence runs from 0 to 1.
type Summary struct {
	Tempo           float64 // BPM; 0 if there is no audible beat
	TempoConfidence float64
	Key             Key
	KeyConfidence   float64

	// Parts of the energy score. They only mean something in comparison with
	// other tracks; see Energy.
	Loudness   float64 // dB
	Brightness float64 // octaves above 1 Hz
	Onsets     float64 // per second
}

// Track holds measurements over time, so that any part can be summarised
// without reading the audio again.
type Track struct {
	onset      []float64     // strength of new notes, onsetRate per second
	power      []float64     // same rate
	brightness []float64     // same rate, NaN in silence
	bass       []float64     // same rate, power below bassLimit
	beat       []float64     // like onset, but the same at any volume
	chroma     [][12]float64 // chromaRate per second, C first
}

// Analyze measures a whole track. Use the full-rate audio, not the 16 kHz copy.
func Analyze(m audio.Mono) *Track {
	t := &Track{}
	t.measureOnsets(m)
	t.measureChroma(m)
	return t
}

// Whole summarises the full track.
func (t *Track) Whole() Summary { return t.Between(0, math.Inf(1)) }

// Between summarises the part from start to end, in seconds.
func (t *Track) Between(start, end float64) Summary {
	onset := part(t.onset, start, end, onsetRate)
	var s Summary
	s.Tempo, s.TempoConfidence = tempo(onset)
	s.Key, s.KeyConfidence = findKey(part(t.chroma, start, end, chromaRate))
	s.Onsets = countOnsets(onset)
	s.Loudness = loudness(part(t.power, start, end, onsetRate))

	sum, n := 0.0, 0
	for _, b := range part(t.brightness, start, end, onsetRate) {
		if !math.IsNaN(b) {
			sum += b
			n++
		}
	}
	if n > 0 {
		s.Brightness = sum / float64(n)
	}
	return s
}

func part[T any](v []T, start, end float64, rate int) []T {
	n := float64(len(v))
	from := math.Min(math.Max(start*float64(rate), 0), n)
	to := math.Min(math.Max(end*float64(rate), from), n)
	return v[int(from):int(to)]
}

// spectra calls f with the power spectrum of each frame. Frames are centred on
// multiples of 1/perSecond, so timing does not drift at any sample rate.
func spectra(m audio.Mono, seconds float64, perSecond int, f func(power []float64, binHz float64)) {
	size := 1 << int(math.Round(math.Log2(seconds*float64(m.Rate))))
	fft := fourier.NewFFT(size)
	window := make([]float64, size)
	for i := range window {
		// Scaled so that a full-scale sine has a peak power of 1.
		window[i] = (1 - math.Cos(2*math.Pi*float64(i)/float64(size))) * 2 / float64(size)
	}
	frame := make([]float64, size)
	coeffs := make([]complex128, size/2+1)
	power := make([]float64, size/2+1)
	for n := 0; ; n++ {
		centre := n * m.Rate / perSecond
		if centre >= len(m.Samples) {
			return
		}
		for i := range frame {
			frame[i] = 0
			if j := centre - size/2 + i; j >= 0 && j < len(m.Samples) {
				frame[i] = float64(m.Samples[j]) * window[i]
			}
		}
		fft.Coefficients(coeffs, frame)
		for i, c := range coeffs {
			a := cmplx.Abs(c)
			power[i] = a * a
		}
		f(power, float64(m.Rate)/float64(size))
	}
}

func (t *Track) measureOnsets(m audio.Mono) {
	var (
		bandOf    []int
		now, prev [melBands]float64
		first     = true
		raw, last [melBands]float64 // power per band, now and before
		level     float64           // average power of the last second or so
	)
	spectra(m, 0.046, onsetRate, func(power []float64, binHz float64) {
		if bandOf == nil {
			bandOf = melBandOf(len(power), binHz)
		}
		total, weighted, bass := 0.0, 0.0, 0.0
		now = [melBands]float64{}
		for i, p := range power {
			if b := bandOf[i]; b >= 0 {
				now[b] += p
				total += p
				weighted += p * float64(i) * binHz
				if float64(i)*binHz < bassLimit {
					bass += p
				}
			}
		}
		raw = now
		flux := 0.0
		for b := range now {
			now[b] = math.Log10(1 + 1e4*now[b])
			flux += math.Max(0, now[b]-prev[b])
		}
		if first {
			flux, first = 0, false
		}
		prev = now
		beat := 0.0
		level += (total - level) / onsetRate
		if level > 1e-9 && total > 1e-9 {
			for b := range raw {
				beat += math.Max(0, math.Log10((level+1e3*raw[b])/(level+1e3*last[b])))
			}
		}
		last = raw

		bright := math.NaN()
		if total > 1e-7 {
			bright = math.Log2(math.Max(weighted/total, 1))
		}
		t.onset = append(t.onset, flux)
		t.power = append(t.power, total)
		t.bass = append(t.bass, bass)
		t.beat = append(t.beat, beat)
		t.brightness = append(t.brightness, bright)
	})
}

// melBandOf assigns FFT bins between 30 Hz and 16 kHz to bands, -1 for none.
func melBandOf(bins int, binHz float64) []int {
	mel := func(hz float64) float64 { return math.Log(1 + hz/700) }
	lo, hi := mel(30), mel(16000)
	out := make([]int, bins)
	for i := range out {
		b := int(math.Floor((mel(float64(i)*binHz) - lo) / (hi - lo) * melBands))
		if b < 0 || b >= melBands {
			b = -1
		}
		out[i] = b
	}
	return out
}

// loudness averages the louder parts, so a quiet intro does not count.
func loudness(power []float64) float64 {
	const silence = 1e-10
	mean := func(min float64) float64 {
		sum, n := 0.0, 0
		for _, p := range power {
			if p > min {
				sum += p
				n++
			}
		}
		if n == 0 {
			return silence
		}
		return sum / float64(n)
	}
	return 10 * math.Log10(mean(mean(silence)/10))
}

// Energy combines loudness, brightness and onsets into one value from 0 to 1
// per item, by ranking each of them within the given library.
func Energy(library []Summary) []float64 {
	out := make([]float64, len(library))
	for _, get := range []func(Summary) float64{
		func(s Summary) float64 { return s.Loudness },
		func(s Summary) float64 { return s.Brightness },
		func(s Summary) float64 { return s.Onsets },
	} {
		values := make([]float64, len(library))
		for i, s := range library {
			values[i] = get(s)
		}
		for i, r := range Ranks(values) {
			out[i] += r / 3
		}
	}
	return out
}
