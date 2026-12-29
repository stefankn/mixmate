package embed

import (
	"fmt"
	"path/filepath"

	ort "github.com/yalue/onnxruntime_go"
)

// VoiceName is the file name of the vocal classifier, without ".onnx".
const VoiceName = "voice_instrumental-discogs-effnet-1"

// Voice recognises singing in the patches of a Model.
type Voice struct {
	session *ort.DynamicAdvancedSession
}

// LoadVoice opens the vocal classifier. See Load for libPath.
func LoadVoice(libPath, modelPath string) (*Voice, error) {
	s, err := open(libPath, modelPath, "embeddings", "activations")
	if err != nil {
		return nil, err
	}
	return &Voice{session: s}, nil
}

// LoadBoth opens the model and the vocal classifier from the assets folder.
func LoadBoth(assets string) (*Model, *Voice, error) {
	lib, err := filepath.Abs(filepath.Join(assets, filepath.FromSlash(RuntimeFile())))
	if err != nil {
		return nil, nil, err
	}
	m, err := Load(lib, filepath.Join(assets, "models", ModelName+".onnx"))
	if err != nil {
		return nil, nil, err
	}
	v, err := LoadVoice(lib, filepath.Join(assets, "models", VoiceName+".onnx"))
	if err != nil {
		m.Close()
		return nil, nil, err
	}
	return m, v, nil
}

// Close releases the classifier.
func (v *Voice) Close() error { return v.session.Destroy() }

// Vocals returns for each raw patch, from 0 to 1, how sure the classifier is
// that it has vocals. It does not work on the result of Average, which is scaled.
func (v *Voice) Vocals(patches [][]float32) ([]float32, error) {
	if len(patches) == 0 {
		return nil, nil
	}
	n := int64(len(patches))
	input := make([]float32, 0, len(patches)*Dim)
	for _, p := range patches {
		input = append(input, p...)
	}
	in, err := ort.NewTensor(ort.NewShape(n, Dim), input)
	if err != nil {
		return nil, err
	}
	defer in.Destroy()
	classes := make([]float32, 2*len(patches)) // instrumental and voice, per patch
	out, err := ort.NewTensor(ort.NewShape(n, 2), classes)
	if err != nil {
		return nil, err
	}
	defer out.Destroy()
	if err := v.session.Run([]ort.Value{in}, []ort.Value{out}); err != nil {
		return nil, fmt.Errorf("run vocal classifier: %w", err)
	}
	vocals := make([]float32, len(patches))
	for i := range vocals {
		vocals[i] = classes[2*i+1]
	}
	return vocals, nil
}
