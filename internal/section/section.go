// Package section divides a track into parts that can be matched separately.
package section

// Span is a part of a track, in seconds.
type Span struct{ Start, End float64 }

const (
	length = 30.0
	step   = 15.0
)

// Fixed returns overlapping 30-second windows that start every 15 seconds. The
// last one ends with the track. A track shorter than a window is one span.
func Fixed(duration float64) []Span {
	if duration <= length {
		return []Span{{0, duration}}
	}
	var out []Span
	start := 0.0
	for ; start+length < duration; start += step {
		out = append(out, Span{start, start + length})
	}
	return append(out, Span{duration - length, duration})
}
