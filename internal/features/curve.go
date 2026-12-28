package features

import (
	"math"
	"slices"
)

const (
	// CurveStep is the time between two values of a Curve, in seconds.
	CurveStep = 2
	bassLimit = 150 // Hz
	quietest  = -100
)

// Curve describes how a track develops, with one value per CurveStep.
type Curve struct {
	Loudness []float32 // dB
	Bass     []float32 // dB
	Beat     []float32 // strength of the rhythm, the same at any volume
}

// Curve returns how the track develops.
func (t *Track) Curve() Curve {
	decibels := func(power []float64) float32 {
		sum := 0.0
		for _, p := range power {
			sum += p / float64(len(power))
		}
		return float32(math.Max(quietest, 10*math.Log10(sum+1e-12)))
	}
	beat := flatten(t.beat)
	var c Curve
	const n = CurveStep * onsetRate
	for from := 0; from+n/2 <= len(t.power); from += n { // a shorter last part is left out
		to := min(from+n, len(t.power))
		c.Loudness = append(c.Loudness, decibels(t.power[from:to]))
		c.Bass = append(c.Bass, decibels(t.bass[from:to]))
		sum := 0.0
		for _, b := range beat[from:to] {
			sum += b / float64(to-from)
		}
		c.Beat = append(c.Beat, float32(sum))
	}
	return c
}

// Edge describes a quiet start or end of a track. The zero value means that the
// track has none.
type Edge struct {
	Seconds float64 // how long it lasts
	Quieter float64 // dB below the rest of the track
	Beat    float64 // seconds until the beat comes in; 0 if there is no clear moment
}

// All limits below were chosen on 88 pop and dance tracks. They are applied on
// demand, so changing them needs no new analysis.
const (
	phrase      = 4  // values that are averaged, so one loud moment does not count
	silent      = 30 // dB below the usual level
	leastIntro  = 16 // seconds; many songs start with a shorter quiet bit
	leastOutro  = 12 // seconds
	introLevel  = 6  // dB that an intro must be quieter
	steadyBeat  = 0.5
	fadingBeat  = 0.6
	missingBass = 6 // dB that the bass drops more than the rest
)

// Intro reports whether the track starts quietly and builds up.
func (c Curve) Intro() Edge {
	n := len(c.Loudness)
	if n < 4*phrase {
		return Edge{}
	}
	usual, beat := median(c.Loudness), median(c.Beat)
	first := 0
	for first < n && float64(c.Loudness[first]) < usual-silent {
		first++
	}
	arrival := first
	for ; ; arrival++ {
		if arrival > n/2 {
			return Edge{} // quiet for so long that it is not an intro
		}
		if float64(c.Loudness[arrival]) >= usual-6 && average(c.Loudness[arrival:arrival+phrase]) >= usual-4 {
			break
		}
	}
	e := Edge{Seconds: float64(arrival * CurveStep)}
	if (arrival-first)*CurveStep < leastIntro {
		return Edge{}
	}
	e.Quieter = usual - average(c.Loudness[first:arrival])
	if e.Quieter < introLevel {
		return Edge{}
	}
	for i := first + 1; i < arrival; i++ { // the very first sound always looks like a beat
		if float64(c.Beat[i]) >= steadyBeat*beat && average(c.Beat[i:i+phrase]) >= steadyBeat*beat {
			if i > first+1 {
				e.Beat = float64(i * CurveStep)
			}
			break
		}
	}
	return e
}

// Outro reports whether the track winds down before it ends. A fade-out is not
// an outro: there the beat and bass continue while everything gets quieter.
func (c Curve) Outro() Edge {
	n := len(c.Loudness)
	if n < 4*phrase {
		return Edge{}
	}
	usual, bass, beat := median(c.Loudness), median(c.Bass), median(c.Beat)
	last := n - 1
	for last > 0 && float64(c.Loudness[last]) < usual-silent {
		last--
	}
	leave := last
	for ; ; leave-- {
		if leave < n/2 {
			return Edge{}
		}
		if float64(c.Loudness[leave]) >= usual-6 && average(c.Loudness[leave-phrase+1:leave+1]) >= usual-3 {
			break
		}
	}
	calm, sum := 0, 0.0
	for i := leave + 1; i <= last; i++ {
		down := usual - float64(c.Loudness[i])
		sum += down
		if down < 3 || down > 20 {
			continue
		}
		if float64(c.Beat[i]) < fadingBeat*beat || bass-float64(c.Bass[i])-down > missingBass {
			calm++
		}
	}
	length := last - leave
	if calm*CurveStep < leastOutro || float64(calm) < 0.6*float64(length) {
		return Edge{}
	}
	return Edge{Seconds: float64((n - 1 - leave) * CurveStep), Quieter: sum / float64(length)}
}

func average(v []float32) float64 {
	sum := 0.0
	for _, x := range v {
		sum += float64(x)
	}
	return sum / float64(len(v))
}

func median(v []float32) float64 {
	sorted := slices.Sorted(slices.Values(v))
	return float64(sorted[len(sorted)/2])
}
