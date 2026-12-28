package audio

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func tone(freq float64, rate, n int) Mono {
	s := make([]float32, n)
	for i := range s {
		s[i] = float32(math.Sin(2 * math.Pi * freq * float64(i) / float64(rate)))
	}
	return Mono{Samples: s, Rate: rate}
}

// peak ignores the ends, where the filter runs past the audio.
func peak(s []float32) float64 {
	p := 0.0
	for _, v := range s[1000 : len(s)-1000] {
		p = math.Max(p, math.Abs(float64(v)))
	}
	return p
}

func TestResampleKeepsAudibleTones(t *testing.T) {
	for _, rate := range []int{44100, 48000, 22050, 96000, 8000} {
		got := Resample(tone(1000, rate, 2*rate), 16000)
		want := tone(1000, 16000, 32000)
		if len(got.Samples) != len(want.Samples) {
			t.Fatalf("%d Hz: got %d samples, want %d", rate, len(got.Samples), len(want.Samples))
		}
		for i := 1000; i < len(want.Samples)-1000; i++ {
			if d := math.Abs(float64(got.Samples[i] - want.Samples[i])); d > 1e-3 {
				t.Fatalf("%d Hz: sample %d differs by %g", rate, i, d)
			}
		}
	}
}

func TestResampleRemovesAliases(t *testing.T) {
	for _, freq := range []float64{8100, 10000, 15000, 20000} {
		if p := peak(Resample(tone(freq, 44100, 88200), 16000).Samples); p > 1e-3 {
			t.Errorf("%g Hz tone leaves a peak of %g", freq, p)
		}
	}
}

// TestResampleRollOff guards the match with Essentia's filter. The expected
// levels were measured from Essentia itself.
func TestResampleRollOff(t *testing.T) {
	for freq, want := range map[float64]float64{6000: 0, 7000: -0.3, 7200: -2.1, 7400: -7.9, 7600: -19.9} {
		s := Resample(tone(freq, 44100, 88200), 16000).Samples
		sum := 0.0
		for _, v := range s[1000 : len(s)-1000] {
			sum += float64(v) * float64(v)
		}
		got := 10 * math.Log10(2*sum/float64(len(s)-2000))
		if math.Abs(got-want) > 0.7 {
			t.Errorf("%g Hz: %.1f dB, want %.1f dB", freq, got, want)
		}
	}
}

func TestDecodeBadFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"bad.mp3", "bad.wav", "bad.flac", "empty.mp3", "empty.wav", "empty.flac"} {
		path := filepath.Join(dir, name)
		var data []byte
		if name[:3] == "bad" {
			data = []byte("this is not audio, only some text that is long enough to be read")
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Decode(path); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	path := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(path); !errors.Is(err, ErrUnsupported) {
		t.Errorf("got %v, want ErrUnsupported", err)
	}
}
