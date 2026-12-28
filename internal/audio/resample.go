package audio

import "math"

// The filter copies the one in Essentia's MonoLoader, measured with impulses at
// 44.1 to 16 kHz. The model is sensitive to the treble roll-off: a sharper,
// "better" filter gives noticeably different embeddings.
const (
	cutoffShare = 0.92 // half amplitude point, as a share of the usable band
	kaiserBeta  = 11.0
	halfWidth   = 43.54 // in samples at the lower of the two rates
)

// Resample converts m to the given rate.
//
// It low-pass filters before reducing the rate. beep's resampler only
// interpolates, so treble above the new limit would fold back into the
// spectrum the model sees.
func Resample(m Mono, rate int) Mono {
	if m.Rate == rate || len(m.Samples) == 0 {
		return Mono{Samples: m.Samples, Rate: rate}
	}
	g := gcd(m.Rate, rate)
	up, down := rate/g, m.Rate/g

	// The cutoff is in cycles per input sample.
	scale := math.Min(1, float64(rate)/float64(m.Rate))
	cutoff := 0.5 * scale * cutoffShare
	half := int(math.Ceil(halfWidth / scale))

	// One set of filter weights for each possible fractional position.
	taps := 2 * half
	phases := make([][]float32, up)
	for p := range phases {
		w := make([]float64, taps)
		frac := float64(p) / float64(up)
		sum := 0.0
		for i := range w {
			x := float64(i-half+1) - frac
			w[i] = 2 * cutoff * sinc(2*cutoff*x) * kaiser(x/float64(half))
			sum += w[i]
		}
		phases[p] = make([]float32, taps)
		for i := range w {
			phases[p][i] = float32(w[i] / sum)
		}
	}

	out := make([]float32, (len(m.Samples)*up+down-1)/down)
	for n := range out {
		pos := n * down
		base, weights := pos/up-half+1, phases[pos%up]
		from, to := max(0, -base), min(taps, len(m.Samples)-base)
		if from < to {
			out[n] = dot(m.Samples[base+from:base+to], weights[from:to])
		}
	}
	return Mono{Samples: out, Rate: rate}
}

// dot keeps four running sums so the processor can work on them at once.
func dot(a, b []float32) float32 {
	b = b[:len(a)]
	var s0, s1, s2, s3 float32
	for len(a) >= 4 && len(b) >= 4 {
		s0 += a[0] * b[0]
		s1 += a[1] * b[1]
		s2 += a[2] * b[2]
		s3 += a[3] * b[3]
		a, b = a[4:], b[4:]
	}
	for i := range a {
		s0 += a[i] * b[i]
	}
	return s0 + s1 + s2 + s3
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func sinc(x float64) float64 {
	if x == 0 {
		return 1
	}
	return math.Sin(math.Pi*x) / (math.Pi * x)
}

// kaiser is the window value at x, where the window spans -1 to 1.
func kaiser(x float64) float64 {
	if x <= -1 || x >= 1 {
		return 0
	}
	return bessel0(kaiserBeta*math.Sqrt(1-x*x)) / bessel0(kaiserBeta)
}

func bessel0(x float64) float64 {
	sum, term := 1.0, 1.0
	for k := 1.0; term > sum*1e-12; k++ {
		term *= (x / 2 / k) * (x / 2 / k)
		sum += term
	}
	return sum
}
