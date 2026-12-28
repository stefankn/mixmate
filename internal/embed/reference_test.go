package embed

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stefankn/mixmate/internal/audio"
)

// The reference files come from tools/reference/reference.py.
const (
	root = "../../"

	minClip  = 0.999 // same 16 kHz WAV on both sides
	minTrack = 0.99  // own decoding and resampling
	maxMel   = 0.01  // largest difference in one log mel value
)

type array struct {
	File  string `json:"file"`
	Shape []int  `json:"shape"`
}

type entry struct {
	Name       string `json:"name"`
	WAV        string `json:"wav"`
	Track      string `json:"track"`
	Mel        array  `json:"mel"`
	Embeddings array  `json:"embeddings"`
	Full       array  `json:"full"`
	dir        string
}

func references(t *testing.T, set string) []entry {
	t.Helper()
	dir := filepath.Join(root, "testdata/reference", set)
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if os.IsNotExist(err) {
		t.Skipf("no %s reference files; run tools/reference/reference.py", set)
	}
	if err != nil {
		t.Fatal(err)
	}
	var entries []entry
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatal(err)
	}
	for i := range entries {
		entries[i].dir = dir
	}
	return entries
}

func (e entry) read(t *testing.T, a array) [][]float32 {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(e.dir, a.File))
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != a.Shape[0]*a.Shape[1]*4 {
		t.Fatalf("%s has %d bytes, which does not fit shape %v", a.File, len(data), a.Shape)
	}
	rows := make([][]float32, a.Shape[0])
	for r := range rows {
		rows[r] = make([]float32, a.Shape[1])
		for c := range rows[r] {
			rows[r][c] = math.Float32frombits(binary.LittleEndian.Uint32(data[(r*a.Shape[1]+c)*4:]))
		}
	}
	return rows
}

func loadModel(t *testing.T) *Model {
	t.Helper()
	lib, err := filepath.Abs(filepath.Join(root, "assets", RuntimeFile()))
	if err != nil {
		t.Fatal(err)
	}
	m, err := Load(lib, filepath.Join(root, "assets/models", ModelName+".onnx"))
	if err != nil {
		t.Fatalf("%v (run: go run ./tools/fetch)", err)
	}
	t.Cleanup(func() { m.Close() })
	return m
}

func decode16k(t *testing.T, path string) []float32 {
	t.Helper()
	m, err := audio.Decode(path)
	if err != nil {
		t.Fatal(err)
	}
	return audio.Resample(m, SampleRate).Samples
}

func similarity(a, b [][]float32) float64 { return Dot(Average(a), Average(b)) }

// checkClips compares files that are already 16 kHz mono, so only the
// spectrogram and the model can cause a difference.
func checkClips(t *testing.T, set string) {
	entries := references(t, set)
	m := loadModel(t)
	for _, e := range entries {
		t.Run(e.Name, func(t *testing.T) {
			samples := decode16k(t, filepath.Join(e.dir, e.WAV))

			want := e.read(t, e.Mel)
			got := Mel(samples)
			if len(got) != len(want)*Bands {
				t.Fatalf("got %d mel frames, want %d", len(got)/Bands, len(want))
			}
			worstMel := 0.0
			for i, v := range got {
				worstMel = math.Max(worstMel, math.Abs(float64(v-want[i/Bands][i%Bands])))
			}
			if worstMel > maxMel {
				t.Errorf("mel differs by up to %g", worstMel)
			}

			wantEmb := e.read(t, e.Embeddings)
			gotEmb, err := m.Patches(samples)
			if err != nil {
				t.Fatal(err)
			}
			if len(gotEmb) != len(wantEmb) {
				t.Fatalf("got %d patches, want %d", len(gotEmb), len(wantEmb))
			}
			worst := 1.0
			for i := range gotEmb {
				worst = math.Min(worst, similarity(gotEmb[i:i+1], wantEmb[i:i+1]))
			}
			sim := similarity(gotEmb, wantEmb)
			if sim < minClip || worst < minClip {
				t.Errorf("embedding similarity %.6f, worst patch %.6f", sim, worst)
			}
			t.Logf("similarity %.6f, worst patch %.6f, largest mel difference %.6f", sim, worst, worstMel)
		})
	}
}

func TestSyntheticClip(t *testing.T) { checkClips(t, "synthetic") }

func TestMusicClips(t *testing.T) { checkClips(t, "local") }

// TestTracks starts from the original files, as the app will.
func TestTracks(t *testing.T) {
	const section = 30 // patches, about 30 seconds
	entries := references(t, "local")
	m := loadModel(t)
	var mu sync.Mutex
	averages := map[string][]float32{}
	// The group makes the comparison below wait for the parallel tests.
	t.Run("group", func(t *testing.T) {
		for _, e := range entries {
			t.Run(e.Track, func(t *testing.T) {
				t.Parallel()
				begin := time.Now()
				got, err := m.Patches(decode16k(t, filepath.Join(root, "testdata/tracks", e.Track)))
				if err != nil {
					t.Fatal(err)
				}
				took := time.Since(begin)
				want := e.read(t, e.Full)
				// Decoders may keep or drop a little silence at the ends.
				if d := len(got) - len(want); d < -1 || d > 1 {
					t.Fatalf("got %d patches, want %d", len(got), len(want))
				}
				n := min(len(got), len(want))
				worst := 1.0
				for i := 0; i+section <= n; i += section {
					worst = math.Min(worst, similarity(got[i:i+section], want[i:i+section]))
				}
				sim := similarity(got, want)
				if sim < minTrack || worst < minTrack {
					t.Errorf("similarity %.6f, worst section %.6f", sim, worst)
				}
				mu.Lock()
				averages[e.Track] = Average(got)
				mu.Unlock()
				t.Logf("similarity %.6f, worst 30 s section %.6f, analysed in %.1fs", sim, worst, took.Seconds())
			})
		}
	})
	// For scale: a match between implementations should be far closer than
	// two different songs are to each other.
	for i, a := range entries {
		for _, b := range entries[i+1:] {
			if averages[a.Track] != nil && averages[b.Track] != nil {
				t.Logf("%.3f  %s | %s", Dot(averages[a.Track], averages[b.Track]), a.Name, b.Name)
			}
		}
	}
}

func TestTooShort(t *testing.T) {
	if _, err := loadModel(t).Patches(make([]float32, SampleRate)); err != ErrTooShort {
		t.Errorf("got %v, want ErrTooShort", err)
	}
}

func TestBetween(t *testing.T) {
	patches := make([][]float32, 60)
	for i := range patches {
		patches[i] = []float32{float32(i)}
	}
	got := Between(patches, 15, 45)
	first, last := float64(got[0][0])*PatchSeconds, float64(got[len(got)-1][0])*PatchSeconds+2.048
	if first < 15 || first > 16 || last > 45 || last < 44 {
		t.Errorf("patches cover %.2f to %.2f seconds", first, last)
	}
	if n := len(Between(patches, 100, 130)); n != 0 {
		t.Errorf("got %d patches past the end", n)
	}
}
