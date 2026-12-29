package features

// VocalLevel says how likely a part of a track has vocals. That includes backing
// vocals and synthetic voices.
type VocalLevel int

const (
	NoVocals VocalLevel = iota
	MaybeVocals
	Vocals
)

// VocalSpan is a part of a track with one level, in seconds.
type VocalSpan struct {
	Start, End float64
	Level      VocalLevel
}

// These limits were chosen on four songs with separated vocals. They are applied
// on demand, so changing them needs no new analysis.
const (
	vocalStep   = 4 // scores that are averaged, about 4 seconds
	maybeVocals = 0.4
	sureVocals  = 0.7
)

// VocalSpans divides a track into parts with and without vocals. The scores, from
// 0 to 1, start every step seconds. The spans cover the whole duration; there are
// none without scores.
func VocalSpans(scores []float32, step, duration float64) []VocalSpan {
	var out []VocalSpan
	for from := 0; from < len(scores); from += vocalStep {
		to := min(from+vocalStep, len(scores))
		level := NoVocals
		switch mean := average(scores[from:to]); {
		case mean >= sureVocals:
			level = Vocals
		case mean >= maybeVocals:
			level = MaybeVocals
		}
		end := float64(to) * step
		if to == len(scores) {
			end = duration // the last score also covers what is left
		}
		if n := len(out); n > 0 && out[n-1].Level == level {
			out[n-1].End = end
		} else {
			out = append(out, VocalSpan{float64(from) * step, end, level})
		}
	}
	return out
}
