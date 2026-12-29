package features

import "testing"

func TestWaveform(t *testing.T) {
	samples := make([]float32, 100_003) // does not divide evenly
	for i := range samples {
		if i >= len(samples)/2 {
			samples[i] = 0.5 - float32(i%2) // 0.5 and -0.5
		}
	}
	w := Waveform(samples)
	if len(w) != waveformPoints || w[0] != 0 || w[499] != 0 || w[501] != 0.5 || w[999] != 0.5 {
		t.Errorf("got %d points: %v, %v, %v, %v", len(w), w[0], w[499], w[501], w[999])
	}
	if got := Waveform(samples[:3]); len(got) != 3 {
		t.Errorf("3 samples gave %d points", len(got))
	}
	if got := Waveform(nil); len(got) != 0 {
		t.Errorf("no samples gave %d points", len(got))
	}
}
