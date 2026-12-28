package layout

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// groups makes n embeddings around each of a few random directions.
func groups(count, n int) [][]float32 {
	r := rand.New(rand.NewPCG(1, 2))
	var out [][]float32
	for range count {
		centre := make([]float64, 40)
		for i := range centre {
			centre[i] = r.NormFloat64()
		}
		for range n {
			v, length := make([]float32, len(centre)), 0.0
			for i := range v {
				x := centre[i] + 0.4*r.NormFloat64()
				v[i] = float32(x)
				length += x * x
			}
			for i := range v {
				v[i] /= float32(math.Sqrt(length))
			}
			out = append(out, v)
		}
	}
	return out
}

func TestGroupsStayTogether(t *testing.T) {
	const n = 15
	in := groups(4, n)
	points := Map(in)
	for i, p := range points {
		best, nearest := math.Inf(1), 0
		for j, q := range points {
			if d := math.Hypot(p.X-q.X, p.Y-q.Y); i != j && d < best {
				best, nearest = d, j
			}
		}
		if i/n != nearest/n {
			t.Errorf("track %d of group %d is next to group %d", i, i/n, nearest/n)
		}
	}
	if !slices.Equal(points, Map(in)) {
		t.Error("the same tracks gave another map")
	}
}

func TestSmallMaps(t *testing.T) {
	for n := range 6 {
		different := groups(1, n)
		same := make([][]float32, n)
		for i := range same {
			same[i] = []float32{1}
		}
		for _, in := range [][][]float32{different, same} {
			points := Map(in)
			if len(points) != n {
				t.Fatalf("got %d points for %d tracks", len(points), n)
			}
			for _, p := range points {
				if !(p.X >= 0 && p.X <= 1 && p.Y >= 0 && p.Y <= 1) {
					t.Errorf("%d tracks: got %+v", n, p)
				}
			}
		}
	}
}
