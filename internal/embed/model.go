package embed

import (
	"errors"
	"fmt"
	"math"
	"os"
	"runtime"
	"sync"

	ort "github.com/yalue/onnxruntime_go"
)

const (
	// ModelName identifies stored embeddings; the file is ModelName + ".onnx".
	ModelName = "discogs-effnet-bsdynamic-1"

	// Dim is the length of an embedding.
	Dim = 1280

	patchFrames = 128 // about 2 seconds
	patchHop    = 62  // about 1 second
	batchSize   = 64

	// PatchSeconds is the time between the starts of neighbouring patches.
	PatchSeconds = float64(patchHop*hopSize) / SampleRate
)

// ErrTooShort means the audio does not fill a single patch.
var ErrTooShort = errors.New("audio is too short to analyse")

var (
	envOnce sync.Once
	envErr  error
)

// Model runs Discogs-EffNet.
type Model struct {
	session *ort.DynamicAdvancedSession
}

// RuntimeFile is where tools/fetch puts ONNX Runtime for this system, relative
// to the assets folder. It is empty if the system is not supported.
func RuntimeFile() string {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "darwin/arm64":
		return "onnxruntime/darwin-arm64/libonnxruntime.dylib"
	case "windows/amd64":
		return "onnxruntime/windows-amd64/onnxruntime.dll"
	}
	return ""
}

// Load starts ONNX Runtime from the shared library at libPath and opens the
// model. The library is loaded once per process, so later calls reuse it.
func Load(libPath, modelPath string) (*Model, error) {
	s, err := open(libPath, modelPath, "melspectrogram", "embeddings")
	if err != nil {
		return nil, err
	}
	return &Model{session: s}, nil
}

func open(libPath, modelPath, input, output string) (*ort.DynamicAdvancedSession, error) {
	envOnce.Do(func() {
		if envErr = preload(libPath); envErr != nil {
			return
		}
		ort.SetSharedLibraryPath(libPath)
		if envErr = ort.InitializeEnvironment(); envErr == nil {
			envErr = ort.DisableTelemetry()
		}
	})
	if envErr != nil {
		return nil, fmt.Errorf("start ONNX Runtime: %w", envErr)
	}
	data, err := os.ReadFile(modelPath)
	if err != nil {
		return nil, err
	}
	s, err := ort.NewDynamicAdvancedSessionWithONNXData(data,
		[]string{input}, []string{output}, nil)
	if err != nil {
		return nil, fmt.Errorf("open model: %w", err)
	}
	return s, nil
}

// Close releases the model.
func (m *Model) Close() error { return m.session.Destroy() }

// Patches returns one raw embedding per patch of 16 kHz mono audio. Patch i
// starts at i*PatchSeconds.
func (m *Model) Patches(samples []float32) ([][]float32, error) {
	mel := Mel(samples)
	frames := len(mel) / Bands
	if frames < patchFrames {
		return nil, ErrTooShort
	}
	count := (frames-patchFrames)/patchHop + 1
	out := make([][]float32, 0, count)
	for first := 0; first < count; first += batchSize {
		n := min(batchSize, count-first)
		input := make([]float32, 0, n*patchFrames*Bands)
		for p := first; p < first+n; p++ {
			start := p * patchHop * Bands
			input = append(input, mel[start:start+patchFrames*Bands]...)
		}
		result, err := m.run(input, n)
		if err != nil {
			return nil, err
		}
		for i := range n {
			out = append(out, result[i*Dim:(i+1)*Dim:(i+1)*Dim])
		}
	}
	return out, nil
}

func (m *Model) run(input []float32, n int) ([]float32, error) {
	in, err := ort.NewTensor(ort.NewShape(int64(n), patchFrames, Bands), input)
	if err != nil {
		return nil, err
	}
	defer in.Destroy()
	output := make([]float32, n*Dim)
	out, err := ort.NewTensor(ort.NewShape(int64(n), Dim), output)
	if err != nil {
		return nil, err
	}
	defer out.Destroy()
	if err := m.session.Run([]ort.Value{in}, []ort.Value{out}); err != nil {
		return nil, fmt.Errorf("run model: %w", err)
	}
	return output, nil
}

// Between returns the patches that lie within start and end, in seconds.
func Between(patches [][]float32, start, end float64) [][]float32 {
	const length = float64(patchFrames*hopSize) / SampleRate
	from := min(max(int(math.Ceil(start/PatchSeconds)), 0), len(patches))
	to := min(max(int(math.Floor((end-length)/PatchSeconds))+1, from), len(patches))
	return patches[from:to]
}

// Average combines patches into one embedding of length 1, so the cosine
// similarity of two results is their dot product.
func Average(patches [][]float32) []float32 {
	sum := make([]float64, Dim)
	for _, p := range patches {
		for i, v := range p {
			sum[i] += float64(v)
		}
	}
	norm := 0.0
	for _, v := range sum {
		norm += v * v
	}
	norm = math.Sqrt(norm)
	out := make([]float32, Dim)
	if norm == 0 {
		return out
	}
	for i, v := range sum {
		out[i] = float32(v / norm)
	}
	return out
}

// Dot is the cosine similarity of two embeddings from Average.
func Dot(a, b []float32) float64 {
	sum := 0.0
	for i := range a {
		sum += float64(a[i]) * float64(b[i])
	}
	return sum
}
