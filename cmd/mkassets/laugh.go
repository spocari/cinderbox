package main

import (
	"math"
	"math/rand/v2"

	"github.com/spocari/tracker"
)

// The wizard's voice: a buzz and some breath, sent through the resonances
// that make a vowel.

// vowel is its lowest resonances, in Hz.
type vowel [4]float64

var (
	vowelA = vowel{780, 1250, 2550, 3500}
	vowelE = vowel{560, 1750, 2500, 3500}
	vowelO = vowel{480, 900, 2400, 3300}
)

// ha is one syllable of a laugh.
type ha struct {
	at, long float64 // seconds
	from, to float64 // pitch, in Hz
	loud     float64
	v        vowel
}

// laugh says some syllables. rasp, 0 to 1, is how hoarse the voice is; echo is
// how much of it comes back, as from a great hall.
func laugh(name string, secs, rasp, echo float64, has []ha) *tracker.Sample {
	r := rand.New(rand.NewPCG(7, uint64(len(name))))
	out := make([]float64, int(secs*rate))
	for _, h := range has {
		var y1, y2 [4]float64
		phase, wobble := 0.0, 0.0
		for i := range int(h.long * rate) {
			at := int(h.at*rate) + i
			if at >= len(out) {
				break
			}
			t := float64(i) / rate
			k := t / h.long
			wobble += (r.Float64()*2 - 1 - wobble) * 0.02
			pitch := (h.from + (h.to-h.from)*k) * (1 + 0.25*rasp*wobble)
			if h.long > 0.4 { // a long one trembles
				pitch *= 1 + 0.05*math.Sin(2*math.Pi*6.5*t)
			}
			phase += pitch / rate
			// First the breath of the h, then the voice.
			on := min(1, max(0, (t-0.035)/0.025))
			buzz := tone("saw", phase) * (1 - 0.6*rasp*(0.5+0.5*math.Sin(math.Pi*phase)))
			in := buzz*on + (r.Float64()*2-1)*(0.45*(1-on)+0.3*rasp*on)
			v := 0.0
			for f, hz := range h.v {
				wide := 70 + 0.05*hz
				q := math.Exp(-math.Pi * wide / rate)
				y := in*(1-q) + 2*q*math.Cos(2*math.Pi*hz/rate)*y1[f] - q*q*y2[f]
				y1[f], y2[f] = y, y1[f]
				v += y * [4]float64{1, 0.9, 0.7, 0.4}[f]
			}
			out[at] += v * h.loud * min(1, t/0.02) * min(1, (1-k)/0.45)
		}
	}
	most := 0.0
	for i := range out {
		if back := i - rate*19/100; back >= 0 {
			out[i] += echo * out[back]
		}
		most = max(most, math.Abs(out[i]))
	}
	return smp(name, secs, func(t float64, _ *rand.Rand) float64 {
		return 0.95 * out[min(len(out)-1, int(math.Round(t*rate)))] / most
	})
}

// cackle is low and hoarse, slow at first: he is pleased with himself.
func cackle() *tracker.Sample {
	return laugh("cackle", 3.2, 0.9, 0.35, []ha{
		{0.00, 0.30, 135, 105, 0.7, vowelO},
		{0.38, 0.26, 150, 120, 0.8, vowelE},
		{0.68, 0.19, 185, 145, 0.9, vowelE},
		{0.89, 0.18, 200, 155, 1.0, vowelE},
		{1.09, 0.18, 190, 145, 1.0, vowelE},
		{1.29, 0.19, 170, 130, 0.9, vowelE},
		{1.51, 0.22, 150, 115, 0.9, vowelA},
		{1.77, 0.90, 135, 75, 0.9, vowelA},
	})
}

// maniacal climbs until the voice breaks, and comes down howling.
func maniacal() *tracker.Sample {
	return laugh("laugh", 3.3, 0.45, 0.4, []ha{
		{0.00, 0.28, 170, 260, 0.7, vowelO},
		{0.30, 0.16, 250, 215, 0.8, vowelA},
		{0.46, 0.15, 280, 235, 0.8, vowelA},
		{0.61, 0.15, 315, 260, 0.9, vowelA},
		{0.76, 0.14, 355, 290, 0.9, vowelA},
		{0.90, 0.14, 400, 330, 1.0, vowelA},
		{1.04, 0.14, 450, 360, 1.0, vowelA},
		{1.18, 0.26, 520, 400, 1.0, vowelE},
		{1.50, 0.15, 420, 340, 1.0, vowelA},
		{1.65, 0.15, 380, 310, 1.0, vowelA},
		{1.80, 0.15, 340, 275, 1.0, vowelA},
		{1.95, 0.95, 440, 170, 1.0, vowelA},
	})
}
