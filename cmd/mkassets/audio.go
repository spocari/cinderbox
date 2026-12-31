package main

import (
	"math"
	"math/rand/v2"

	"github.com/spocari/tracker"
)

const rate = 22050

// tone is one of the simple waves everything is made of.
func tone(shape string, phase float64) float64 {
	phase -= math.Floor(phase)
	switch shape {
	case "saw":
		return 2*phase - 1
	case "square":
		if phase < 0.5 {
			return 0.7
		}
		return -0.7
	case "tri":
		return 1 - 4*math.Abs(phase-0.5)
	}
	return math.Sin(2 * math.Pi * phase)
}

// smp is a sample of so many seconds, f giving the wave at each time.
func smp(name string, seconds float64, f func(t float64, r *rand.Rand) float64) *tracker.Sample {
	r := rand.New(rand.NewPCG(1, uint64(len(name))))
	d := make([]float32, int(seconds*rate))
	for i := range d {
		d[i] = float32(max(-1, min(1, f(float64(i)/rate, r))))
	}
	// End in silence, so nothing clicks.
	for i := range min(200, len(d)) {
		d[len(d)-1-i] *= float32(i) / 200
	}
	return &tracker.Sample{Name: name, Data: d, C5: rate, Volume: 64, GlobalVolume: 64}
}

// voice is a note that rings out, tuned so that C-5 plays middle C.
func voice(name, shape string, seconds, attack, decay float64, detune ...float64) *tracker.Sample {
	const c = 261.626
	return smp(name, seconds, func(t float64, _ *rand.Rand) float64 {
		v := tone(shape, c*t)
		for _, d := range detune {
			v += tone(shape, c*t*d)
		}
		v /= float64(1 + len(detune))
		return v * min(1, t/attack) * math.Exp(-t*decay)
	})
}

func newSong(title string, channels, speed, tempo int, ss ...*tracker.Sample) *tracker.Song {
	s := &tracker.Song{Title: title, Format: tracker.FormatIT, Channels: channels, Samples: ss, Speed: speed, Tempo: tempo,
		GlobalVolume: 128, MixVolume: 64, Linear: true, PanSeparation: 128}
	for i := range s.ChannelPan {
		s.ChannelPan[i], s.ChannelVolume[i] = 32, 64
	}
	return s
}

// music is one quiet song that goes round: slow chords, a plucked line that
// wanders over them and now and then a tune.
func music() ([]byte, error) {
	const (
		padA = iota
		padB
		padC
		bassCh
		pluckCh
		leadCh
		channels
	)
	bass := voice("bass", "tri", 1.6, 0.01, 1.8, 0.5)
	pad := voice("pad", "saw", 4.2, 0.7, 0.45, 1.004, 0.996)
	pluck := voice("pluck", "tri", 0.9, 0.003, 5, 2.002)
	lead := voice("lead", "sine", 1.8, 0.04, 1.5, 1.003)
	s := newSong("Cinderbox", channels, 6, 84, bass, pad, pluck, lead)
	s.MixVolume = 48
	for ch, p := range map[int]int{padA: 12, padB: 32, padC: 52, pluckCh: 44, leadCh: 22} {
		s.ChannelPan[ch] = p
	}
	const c5, x = 61, 99
	type chord [3]int
	am, f, c, g, dm, e := chord{-3, 0, 4}, chord{-7, -3, 0}, chord{-5, 0, 4}, chord{-5, -1, 2}, chord{-7, -3, 2}, chord{-4, -1, 4}
	pattern := func(ch [4]chord, line []int, busy bool) int {
		p := tracker.Pattern{Rows: 64, Cells: make([]tracker.Cell, 64*channels)}
		put := func(r, c, sample, note, vol int) {
			*p.At(r, c, channels) = tracker.Cell{Note: uint8(note), Instrument: uint8(sample), Vol: tracker.VolSet, VolParam: uint8(vol)}
		}
		for bar, c := range ch {
			at := bar * 16
			for i, n := range c {
				put(at, padA+i, 2, c5+n, 20)
			}
			put(at, bassCh, 1, c5-12+c[0], 38)
			put(at+10, bassCh, 1, c5-12+c[2]-12, 26)
			steps := []int{0, 4, 6, 10, 14}
			if busy {
				steps = []int{0, 2, 4, 6, 8, 10, 12, 14}
			}
			for i, r := range steps {
				put(at+r, pluckCh, 3, c5+12+c[(i*2+bar)%3], 15+i%3*4)
			}
		}
		for i, n := range line {
			if n != x {
				put(i*4, leadCh, 4, c5+n, 26)
			}
		}
		s.Patterns = append(s.Patterns, p)
		return len(s.Patterns) - 1
	}
	a := pattern([4]chord{am, f, c, g}, nil, false)
	b := pattern([4]chord{am, f, c, g}, []int{12, x, 9, 7, 9, x, x, x, 7, x, 4, 7, 2, x, x, x}, false)
	d := pattern([4]chord{dm, am, e, am}, []int{14, x, 12, 9, 12, x, 9, x, 11, x, 8, 11, 9, x, x, x}, true)
	h := pattern([4]chord{f, g, am, am}, nil, true)
	s.Orders = []int{a, b, a, d, h, b, d, h}
	return tracker.WriteIT(s)
}

// sound is one effect, a song of a single short pattern.
type sound struct {
	name  string
	sm    *tracker.Sample
	notes []int // semitones from C-5, one a row of 1/25 s
	vol   int
}

func (s sound) module() ([]byte, error) {
	g := newSong(s.name, 2, 2, 125, s.sm)
	g.MixVolume = 96
	rows := max(32, len(s.notes))
	p := tracker.Pattern{Rows: rows, Cells: make([]tracker.Cell, rows*2)}
	ch := 0
	for i, n := range s.notes {
		if n == 99 {
			continue
		}
		*p.At(i, ch, 2) = tracker.Cell{Note: uint8(61 + n), Instrument: 1, Vol: tracker.VolSet, VolParam: uint8(s.vol)}
		ch ^= 1
	}
	g.Patterns, g.Orders = []tracker.Pattern{p}, []int{0}
	return tracker.WriteIT(g)
}

func sounds() []sound {
	const x = 99
	// sweep goes from one pitch to another.
	sweep := func(name, shape string, secs, from, to, decay, noise float64) *tracker.Sample {
		ph := 0.0
		return smp(name, secs, func(t float64, r *rand.Rand) float64 {
			ph += (from + (to-from)*t/secs) / rate
			return (tone(shape, ph)*(1-noise) + (r.Float64()*2-1)*noise) * math.Exp(-t*decay)
		})
	}
	// rush is noise let through a filter that opens or closes.
	rush := func(name string, secs, from, to, decay float64) *tracker.Sample {
		low, low2 := 0.0, 0.0
		return smp(name, secs, func(t float64, r *rand.Rand) float64 {
			k := min(1, 2*math.Pi*(from+(to-from)*t/secs)/rate)
			low += ((r.Float64()*2 - 1) - low) * k
			low2 += (low - low2) * k
			return low2 * 3.2 * math.Exp(-t*decay)
		})
	}
	boom := func(name string, secs, pitch, decay float64) *tracker.Sample {
		low := 0.0
		return smp(name, secs, func(t float64, r *rand.Rand) float64 {
			k := min(1, 2*math.Pi*(2600*math.Exp(-t*7)+90)/rate)
			low += ((r.Float64()*2 - 1) - low) * k
			thump := math.Sin(2 * math.Pi * (pitch*t + 14*(1-math.Exp(-t*16))))
			return (low*2.2 + thump*0.9) * math.Exp(-t*decay)
		})
	}
	chime := voice("chime", "sine", 1.1, 0.002, 5, 2.76, 5.4)
	return []sound{
		{"fireball", rush("fireball", 0.5, 500, 2600, 5), []int{0}, 46},
		{"blast", boom("blast", 1.6, 42, 3), []int{0}, 64},
		{"quake", boom("quake", 3.2, 27, 1.3), []int{0, x, x, 2, x, x, x, x, -3}, 64},
		{"thunder", rush("thunder", 2.4, 2600, 120, 1.9), []int{0, x, 4, x, x, x, -5, x, x, x, x, -9}, 60},
		{"wave", rush("wave", 2.8, 300, 1100, 1.2), []int{0, x, x, x, x, x, x, x, 2}, 46},
		{"pop", boom("pop", 0.4, 90, 11), []int{0}, 50},
		{"crumble", rush("crumble", 1.1, 900, 200, 3), []int{0, x, x, 3, x, -4}, 44},
		{"hiss", rush("hiss", 0.7, 6000, 3000, 5), []int{0}, 24},
		{"bounce", sweep("bounce", "sine", 0.12, 190, 90, 26, 0.15), []int{0}, 50},
		{"frost", sweep("frost", "sine", 0.4, 700, 1900, 7, 0.35), []int{0}, 30},
		{"freeze", chime, []int{12, 16, x, 19, x, 24}, 30},
		{"learn", chime, []int{0, x, 4, x, 7, x, 12, x, x, 7, x, 12}, 44},
		{"victory", chime, []int{0, 7, x, x, 0, 7, x, x, 4, 12, x, x, x, 5, 12, x, x, 7, 14, x, x, x, 12, 16, 19, x, x, x, 24}, 54},
		{"cackle", cackle(), []int{0}, 64},
		{"laugh", maniacal(), []int{0}, 64},
		{"dig", rush("dig", 0.16, 1500, 500, 18), []int{0}, 50},
		{"place", sweep("place", "tri", 0.1, 260, 170, 24, 0.3), []int{0}, 44},
		{"click", sweep("click", "sine", 0.05, 900, 700, 40, 0.1), []int{0}, 34},
	}
}
