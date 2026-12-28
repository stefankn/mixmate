package features

import (
	"math"
	"math/cmplx"
	"sort"
)

const (
	minTempo = 70
	maxTempo = 180

	// Between half and double tempo, prefer the one nearer to this.
	usualTempo  = 120
	usualSpread = 1.0 // octaves
)

// tempo finds the strongest repeating interval in an onset envelope.
// Confidence is how closely the envelope repeats at that interval.
func tempo(onset []float64) (bpm, confidence float64) {
	const minSeconds = 8
	if len(onset) < minSeconds*onsetRate {
		return 0, 0
	}
	env := flatten(onset)
	const beats = 4
	acf := autocorrelate(env, beats*60*onsetRate/minTempo+2)
	if acf == nil {
		return 0, 0
	}

	best, strength := 0.0, 0.0
	score := math.Inf(-1)
	for b := float64(minTempo); b <= maxTempo; b += 0.25 {
		lag := 60 * onsetRate / b
		sum := 0.0
		for k := 1.0; k <= beats; k++ {
			sum += at(acf, k*lag)
		}
		octaves := math.Log2(b/usualTempo) / usualSpread
		if v := sum * math.Exp(-0.5*octaves*octaves); v > score {
			score, best, strength = v, b, sum/beats
		}
	}
	if strength <= 0 {
		return 0, 0
	}
	return refine(env, best), math.Min(strength, 1)
}

// refine uses the full length of the envelope to sharpen a rough tempo.
func refine(env []float64, rough float64) float64 {
	pulse := func(bpm float64) float64 {
		total := 0.0
		for _, harmonic := range []float64{1, 2, 4} {
			step := cmplx.Rect(1, -2*math.Pi*harmonic*bpm/60/onsetRate)
			phase, sum := complex(1, 0), complex(0, 0)
			for _, v := range env {
				sum += complex(v, 0) * phase
				phase *= step
			}
			total += cmplx.Abs(sum)
		}
		return total
	}
	best := rough
	for _, s := range []struct{ width, step float64 }{{1.5, 0.05}, {0.05, 0.01}} {
		centre, top := best, -1.0
		for d := -s.width; d <= s.width+1e-9; d += s.step {
			if v := pulse(centre + d); v > top {
				top, best = v, centre+d
			}
		}
	}
	return math.Round(best*100) / 100
}

// flatten removes slow changes in level, keeping only peaks that stand out
// from the half second around them.
func flatten(onset []float64) []float64 {
	const around = onsetRate / 4
	sums := make([]float64, len(onset)+1)
	for i, v := range onset {
		sums[i+1] = sums[i] + v
	}
	out := make([]float64, len(onset))
	for i, v := range onset {
		from, to := max(0, i-around), min(len(onset), i+around+1)
		out[i] = math.Max(0, v-(sums[to]-sums[from])/float64(to-from))
	}
	return out
}

// autocorrelate returns values for lags up to maxLag, where 1 is a perfect
// repeat and 0 is unrelated. It returns nil for a flat envelope.
func autocorrelate(env []float64, maxLag int) []float64 {
	mean := 0.0
	for _, v := range env {
		mean += v / float64(len(env))
	}
	// A little smoothing accepts beats that fall between two frames.
	x := make([]float64, len(env))
	energy := 0.0
	for i := range x {
		x[i] = env[i]/2 + env[max(i-1, 0)]/4 + env[min(i+1, len(env)-1)]/4 - mean
		energy += x[i] * x[i]
	}
	if energy/float64(len(x)) < 1e-9 {
		return nil
	}
	out := make([]float64, min(maxLag+1, len(x)))
	for lag := range out {
		sum := 0.0
		for i, v := range x[lag:] {
			sum += v * x[i]
		}
		out[lag] = sum / energy * float64(len(x)) / float64(len(x)-lag)
	}
	return out
}

// at reads between two values.
func at(v []float64, pos float64) float64 {
	i := int(pos)
	if i+1 >= len(v) {
		return 0
	}
	f := pos - float64(i)
	return v[i]*(1-f) + v[i+1]*f
}

// countOnsets returns the number of clear note starts per second.
func countOnsets(onset []float64) float64 {
	if len(onset) == 0 {
		return 0
	}
	env := flatten(onset)
	const threshold = 1.0 // summed over all bands, in powers of ten
	n := 0
	for i := 1; i+1 < len(env); i++ {
		if env[i] > threshold && env[i] >= env[i-1] && env[i] > env[i+1] {
			n++
		}
	}
	return float64(n) * onsetRate / float64(len(onset))
}

// Ranks maps values to 0 (lowest) to 1 (highest). Equal values share a rank.
func Ranks(values []float64) []float64 {
	out := make([]float64, len(values))
	if len(values) < 2 {
		for i := range out {
			out[i] = 0.5
		}
		return out
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	for i, v := range values {
		lo := sort.SearchFloat64s(sorted, v)
		hi := sort.Search(len(sorted), func(j int) bool { return sorted[j] > v })
		out[i] = float64(lo+hi-1) / 2 / float64(len(values)-1)
	}
	return out
}
