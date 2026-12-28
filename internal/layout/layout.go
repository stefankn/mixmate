// Package layout places tracks on a map, with similar ones close together.
package layout

import (
	"math"
	"runtime"
	"sync"

	"github.com/stefankn/mixmate/internal/embed"
)

// Point is a position from 0 to 1 on both axes.
type Point struct{ X, Y float64 }

const (
	rounds       = 750
	early        = 250 // rounds in which groups are pulled together more strongly
	exaggeration = 12
	// mostNeighbours is roughly how many tracks each one tries to stay close to.
	mostNeighbours = 30
)

// Map places embeddings of length 1 with t-SNE (Van der Maaten and Hinton,
// 2008), which keeps neighbours together; distances between far groups mean
// little. The same input always gives the same map. Time and memory grow with
// the square of the number of tracks.
func Map(embeddings [][]float32) []Point {
	n := len(embeddings)
	if n < 2 {
		return fit(make([]Point, n))
	}
	dots := make([][]float32, n)
	parallel(n, func(i int) {
		dots[i] = make([]float32, n)
		for j := range n {
			dots[i][j] = float32(embed.Dot(embeddings[i], embeddings[j]))
		}
	})
	at := start(dots)
	near := neighbours(dots)

	speed := math.Max(float64(n)/exaggeration/4, 50)
	step, gain, force := make([]Point, n), make([]Point, n), make([]Point, n)
	for i := range gain {
		gain[i] = Point{1, 1}
	}
	sums := make([]float64, n)
	for round := range rounds {
		pull, momentum := 1.0, 0.8
		if round < early {
			pull, momentum = exaggeration, 0.5
		}
		// Every pair repels; neighbours also attract each other.
		repel := make([]Point, n)
		parallel(n, func(i int) {
			var attract, away Point
			sum := 0.0
			for j := range n {
				if i == j {
					continue
				}
				dx, dy := at[i].X-at[j].X, at[i].Y-at[j].Y
				q := 1 / (1 + dx*dx + dy*dy)
				p := float64(near[i][j]) * pull * q
				sum += q
				attract.X += p * dx
				attract.Y += p * dy
				away.X += q * q * dx
				away.Y += q * q * dy
			}
			sums[i], force[i], repel[i] = sum, attract, away
		})
		total := 0.0
		for _, s := range sums {
			total += s
		}
		var middle Point
		for i := range at {
			move(&at[i].X, &step[i].X, &gain[i].X, 4*(force[i].X-repel[i].X/total), speed, momentum)
			move(&at[i].Y, &step[i].Y, &gain[i].Y, 4*(force[i].Y-repel[i].Y/total), speed, momentum)
			middle.X += at[i].X / float64(n)
			middle.Y += at[i].Y / float64(n)
		}
		for i := range at {
			at[i].X -= middle.X
			at[i].Y -= middle.Y
		}
	}
	return fit(at)
}

// move takes one step, faster while the direction stays the same.
func move(at, step, gain *float64, slope, speed, momentum float64) {
	if (slope > 0) == (*step > 0) {
		*gain = math.Max(*gain*0.8, 0.01)
	} else {
		*gain += 0.2
	}
	*step = momentum**step - speed**gain*slope
	*at += *step
}

// neighbours turns similarity into how strongly each pair attracts. Every track
// gets its own reach, so that lonely tracks have neighbours too.
func neighbours(dots [][]float32) [][]float32 {
	n := len(dots)
	want := math.Log(math.Max(1, math.Min(mostNeighbours, float64(n-1)/3)))
	near := make([][]float32, n)
	parallel(n, func(i int) {
		row := make([]float64, n)
		closest := math.Inf(1)
		for j := range n {
			if i != j {
				closest = math.Min(closest, 2-2*float64(dots[i][j]))
			}
		}
		low, high, sharp := 0.0, math.Inf(1), 1.0
		sum := 0.0
		for range 60 {
			sum = 0
			spread := 0.0
			for j := range n {
				if i == j {
					continue
				}
				d := 2 - 2*float64(dots[i][j]) - closest
				row[j] = math.Exp(-d * sharp)
				sum += row[j]
				spread += d * row[j]
			}
			entropy := math.Log(sum) + sharp*spread/sum
			if math.Abs(entropy-want) < 1e-5 {
				break
			}
			if entropy > want {
				low = sharp
				if math.IsInf(high, 1) {
					sharp *= 2
				} else {
					sharp = (low + high) / 2
				}
			} else {
				high = sharp
				sharp = (low + high) / 2
			}
		}
		near[i] = make([]float32, n)
		for j := range n {
			near[i][j] = float32(row[j] / sum)
		}
	})
	for i := range n {
		for j := range i {
			v := (near[i][j] + near[j][i]) / float32(2*n)
			near[i][j], near[j][i] = v, v
		}
	}
	return near
}

// start spreads the tracks along the two directions in which they differ most.
// Starting there instead of at random gives the same map every time.
func start(dots [][]float32) []Point {
	n := len(dots)
	mean, all := make([]float64, n), 0.0
	for i := range n {
		for j := range n {
			mean[i] += float64(dots[i][j]) / float64(n)
		}
		all += mean[i] / float64(n)
	}
	axis := func(other []float64) []float64 {
		v := make([]float64, n)
		for i := range v {
			v[i] = math.Sin(float64(i + 1))
		}
		for range 100 {
			next := make([]float64, n)
			parallel(n, func(i int) {
				for j := range n {
					next[i] += (float64(dots[i][j]) - mean[i] - mean[j] + all) * v[j]
				}
			})
			along := 0.0
			for i := range other {
				along += next[i] * other[i]
			}
			length := 0.0
			for i := range next {
				if other != nil {
					next[i] -= along * other[i]
				}
				length += next[i] * next[i]
			}
			if length < 1e-18 {
				break // the tracks don't differ in this direction
			}
			for i := range next {
				v[i] = next[i] / math.Sqrt(length)
			}
		}
		lean := 0.0
		for _, x := range v {
			lean += x * x * x
		}
		if lean < 0 { // either sign is right; always take the same
			for i := range v {
				v[i] = -v[i]
			}
		}
		return v
	}
	x := axis(nil)
	y := axis(x)
	out := make([]Point, n)
	for i := range out {
		// A little extra keeps identical tracks from sharing one spot.
		out[i] = Point{1e-3*x[i] + 1e-6*math.Sin(float64(7*i)), 1e-3*y[i] + 1e-6*math.Cos(float64(7*i))}
	}
	return out
}

// fit scales the points to fill the map.
func fit(at []Point) []Point {
	scale := func(value func(*Point) *float64) {
		low, high := math.Inf(1), math.Inf(-1)
		for i := range at {
			low, high = math.Min(low, *value(&at[i])), math.Max(high, *value(&at[i]))
		}
		for i := range at {
			v := value(&at[i])
			if high > low {
				*v = (*v - low) / (high - low)
			} else {
				*v = 0.5
			}
		}
	}
	scale(func(p *Point) *float64 { return &p.X })
	scale(func(p *Point) *float64 { return &p.Y })
	return at
}

func parallel(n int, work func(i int)) {
	workers := min(n, max(1, runtime.NumCPU()/2))
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			for i := w; i < n; i += workers {
				work(i)
			}
		})
	}
	wg.Wait()
}
