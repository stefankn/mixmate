package features

import (
	"slices"
	"testing"
)

func TestVocalSpans(t *testing.T) {
	scores := []float32{
		0, 0, 0.1, 0, // none
		0.9, 1, 0.9, 1, // vocals
		1, 1, 0.2, 1, // still vocals: one low score does not count
		0.5, 0.6, 0.4, 0.5, // maybe
		0, 0, // a shorter last part
	}
	want := []VocalSpan{{0, 4, NoVocals}, {4, 12, Vocals}, {12, 16, MaybeVocals}, {16, 19.5, NoVocals}}
	if got := VocalSpans(scores, 1, 19.5); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := VocalSpans(nil, 1, 60); got != nil {
		t.Errorf("without scores: %v", got)
	}
}
