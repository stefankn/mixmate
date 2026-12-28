// Package embed turns 16 kHz audio into Discogs-EffNet sound embeddings.
package embed

import (
	"math"

	"gonum.org/v1/gonum/dsp/fourier"
)

// These settings must match Essentia's TensorflowInputMusiCNN and
// TensorflowPredictEffnetDiscogs, which the model was trained with. A mismatch
// raises no error, it only makes matches worse; the reference test guards it.
const (
	SampleRate = 16000
	Bands      = 96

	frameSize = 512
	hopSize   = 256
	bins      = frameSize/2 + 1
	logScale  = 10000
)

// filter is one triangular mel band, starting at FFT bin first.
type filter struct {
	first   int
	weights []float64
}

var (
	window  = hann()
	filters = melFilters()
)

// Mel returns the log mel spectrogram as consecutive rows of Bands values.
func Mel(samples []float32) []float32 {
	fft := fourier.NewFFT(frameSize)
	frame := make([]float64, frameSize)
	coeffs := make([]complex128, bins)
	power := make([]float64, bins)

	out := make([]float32, 0, (len(samples)/hopSize+2)*Bands)
	// The first frame is centred on sample zero. The last is the first one
	// whose centre is at or past the end.
	for start := -frameSize / 2; start < len(samples); start += hopSize {
		for i := range frame {
			frame[i] = 0
			if j := start + i; j >= 0 && j < len(samples) {
				frame[i] = float64(samples[j]) * window[i]
			}
		}
		fft.Coefficients(coeffs, frame)
		for i, c := range coeffs {
			power[i] = real(c)*real(c) + imag(c)*imag(c)
		}
		for _, f := range filters {
			sum := 0.0
			for i, w := range f.weights {
				sum += power[f.first+i] * w
			}
			out = append(out, float32(math.Log10(1+logScale*sum)))
		}
		if start+frameSize/2 >= len(samples) {
			break
		}
	}
	return out
}

// hann is the symmetric form, which reaches zero at both ends.
func hann() []float64 {
	w := make([]float64, frameSize)
	for i := range w {
		w[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/(frameSize-1))
	}
	return w
}

// melFilters spaces triangles evenly on the Slaney mel scale from 0 Hz to
// 8 kHz. Each is linear in Hz and scaled to unit area.
func melFilters() []filter {
	const binHz = float64(SampleRate) / frameSize
	top := hzToMel(SampleRate / 2)
	edges := make([]float64, Bands+2)
	for i := range edges {
		edges[i] = melToHz(top * float64(i) / (Bands + 1))
	}
	out := make([]filter, Bands)
	for b := range out {
		lo, mid, hi := edges[b], edges[b+1], edges[b+2]
		first := int(math.Ceil(lo / binHz))
		last := min(int(math.Floor(hi/binHz)), bins-1)
		f := filter{first: first}
		for i := first; i <= last; i++ {
			hz := float64(i) * binHz
			w := (hz - lo) / (mid - lo)
			if hz >= mid {
				w = (hi - hz) / (hi - mid)
			}
			f.weights = append(f.weights, w/((hi-lo)/2))
		}
		out[b] = f
	}
	return out
}

// The Slaney scale is linear up to 1 kHz and logarithmic above it.
const (
	melHz     = 200.0 / 3
	melBreak  = 1000 / melHz
	melLogDiv = 27.0
)

var melLogStep = math.Log(6.4) / melLogDiv

func hzToMel(hz float64) float64 {
	if hz < 1000 {
		return hz / melHz
	}
	return melBreak + math.Log(hz/1000)/melLogStep
}

func melToHz(mel float64) float64 {
	if mel < melBreak {
		return mel * melHz
	}
	return 1000 * math.Exp((mel-melBreak)*melLogStep)
}
