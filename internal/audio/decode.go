// Package audio reads music files and prepares samples for analysis.
package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/flac"
	"github.com/gopxl/beep/v2/wav"
	gomp3 "github.com/hajimehoshi/go-mp3"
)

// ErrUnsupported means the file extension is not MP3, WAV or FLAC.
var ErrUnsupported = errors.New("unsupported audio format")

// Mono is single-channel audio with samples nominally between -1 and 1.
type Mono struct {
	Samples []float32
	Rate    int
}

// memFile gives the decoders a seekable file that is already in memory.
type memFile struct{ *bytes.Reader }

func (memFile) Close() error { return nil }

// Decode reads an MP3, WAV or FLAC file and averages its channels.
func Decode(path string) (m Mono, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Mono{}, err
	}
	// Decoders can panic on damaged files; one bad file must not stop a scan.
	defer func() {
		if r := recover(); r != nil {
			m, err = Mono{}, fmt.Errorf("decode %s: damaged file: %v", filepath.Base(path), r)
		}
	}()

	if m, err = decode(data, strings.ToLower(filepath.Ext(path))); err != nil {
		return Mono{}, fmt.Errorf("decode %s: %w", filepath.Base(path), err)
	}
	if len(m.Samples) == 0 {
		return Mono{}, fmt.Errorf("decode %s: no audio", filepath.Base(path))
	}
	return m, nil
}

func decode(data []byte, ext string) (Mono, error) {
	var (
		err    error
		s      beep.StreamSeekCloser
		format beep.Format
		f      = memFile{bytes.NewReader(data)}
	)
	switch ext {
	case ".mp3":
		return decodeMP3(data)
	case ".wav":
		s, format, err = wav.Decode(f)
	case ".flac":
		s, format, err = flac.Decode(f)
	default:
		return Mono{}, ErrUnsupported
	}
	if err != nil {
		return Mono{}, err
	}
	defer s.Close()

	samples := make([]float32, 0, max(s.Len(), 0))
	buf := make([][2]float64, 4096)
	for {
		n, ok := s.Stream(buf)
		for _, v := range buf[:n] {
			samples = append(samples, float32((v[0]+v[1])/2))
		}
		if !ok {
			break
		}
	}
	if err := s.Err(); err != nil {
		return Mono{}, err
	}
	return Mono{Samples: samples, Rate: int(format.SampleRate)}, nil
}

// decodeMP3 uses the decoder behind beep directly, because beep reads it one
// sample at a time, which is several times slower.
func decodeMP3(data []byte) (Mono, error) {
	d, err := gomp3.NewDecoder(bytes.NewReader(data))
	if err != nil {
		return Mono{}, err
	}
	// Always 16-bit stereo, also for mono files.
	pcm, err := io.ReadAll(d)
	if err != nil {
		return Mono{}, err
	}
	samples := make([]float32, len(pcm)/4)
	for i := range samples {
		l := int16(binary.LittleEndian.Uint16(pcm[4*i:]))
		r := int16(binary.LittleEndian.Uint16(pcm[4*i+2:]))
		samples[i] = float32(int32(l)+int32(r)) / 65536
	}
	return Mono{Samples: samples, Rate: d.SampleRate()}, nil
}
