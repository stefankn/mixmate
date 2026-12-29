package features

import "math"

// waveformPoints is more than enough for the width of a window.
const waveformPoints = 1000

// Waveform returns the average level (RMS) in equal parts of the audio, for
// drawing. Peaks would look flat, because most pop songs reach the maximum
// everywhere.
func Waveform(samples []float32) []float32 {
	n := min(waveformPoints, len(samples))
	out := make([]float32, n)
	for i := range out {
		part := samples[i*len(samples)/n : (i+1)*len(samples)/n]
		sum := 0.0
		for _, x := range part {
			sum += float64(x) * float64(x)
		}
		out[i] = float32(math.Sqrt(sum / float64(len(part))))
	}
	return out
}
