package section

import (
	"reflect"
	"testing"
)

func TestFixed(t *testing.T) {
	for duration, want := range map[float64][]Span{
		10: {{0, 10}},
		30: {{0, 30}},
		40: {{0, 30}, {10, 40}},
		60: {{0, 30}, {15, 45}, {30, 60}},
	} {
		if got := Fixed(duration); !reflect.DeepEqual(got, want) {
			t.Errorf("%g seconds: got %v, want %v", duration, got, want)
		}
	}
}
