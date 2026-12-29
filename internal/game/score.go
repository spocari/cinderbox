package game

import "cinderbox/internal/sim"

// Points are for what people built and is no more: each voxel of a building
// counts once, when it first is something else than the generator made it,
// whatever did that. What a material is worth is in the rules. There is one
// total for a world and all its players.
//
// What goes at about the same time and place is counted together in a heap,
// and paid as one event.

// heap is what was destroyed around a place and not paid yet.
type heap struct {
	x0, y0  int // the first voxel
	x, y, z int // sums, since it was last paid
	n       int
	worth   int // in hundredths of a point
	age     int // steps since it was last paid
	quiet   int // steps since the last voxel
}

const (
	heapWide  = 20      // how far from its first voxel a heap takes others
	heapQuiet = 5       // steps without a voxel until it is paid...
	heapWait  = 40      // ...or this many since the last time; a single point always waits
	heapGone  = 30 * 10 // a heap too small to be paid is forgotten
)

// Points is the total.
func (g *Game) Points() int { return g.Meta.Points }

// watchOf is what is left to destroy in a chunk; nil: nothing.
func (g *Game) watchOf(at sim.At) []uint64 {
	w, ok := g.watch[at]
	if !ok {
		w = g.gen.Built(at)
		g.watch[at] = w
	}
	return w
}

// gone takes what was destroyed before a chunk was kept out of the count.
func (g *Game) gone(at sim.At, d sim.Delta) {
	if len(d) == 0 {
		return
	}
	if w := g.watchOf(at); w != nil {
		for _, e := range d {
			w[e.I>>6] &^= 1 << (e.I & 63)
		}
	}
}

// score counts what the last step destroyed.
func (g *Game) score() {
	for _, c := range g.w.Chunks() {
		if !c.TakeNews() {
			continue
		}
		if w := g.watchOf(c.At); w != nil {
			c.Lost(w, func(x, y, z int, was sim.Mat) {
				if g.Meta.Mode != Free {
					g.wreck(x, y, z)
				}
				if p := int(g.Engine.Rules.Materials[was].Points); p > 0 {
					h := g.heapAt(x, y)
					h.x, h.y, h.z, h.n = h.x+x, h.y+y, h.z+z, h.n+1
					h.worth += p
					h.quiet = 0
				}
			})
		}
	}
	kept := g.heaps[:0]
	for _, h := range g.heaps {
		h.age++
		h.quiet++
		if n := h.worth / 100; n > 1 && h.quiet > heapQuiet || n > 0 && h.age >= heapWait {
			g.Meta.Points += n
			mid := func(sum int) float64 { return float64(sum)/float64(h.n) + 0.5 }
			g.events = append(g.events, Event{Kind: Score, X: mid(h.x), Y: mid(h.y), Z: mid(h.z), Size: float64(n)})
			h = heap{x0: h.x0, y0: h.y0, x: h.x / h.n, y: h.y / h.n, z: h.z / h.n, n: 1, worth: h.worth % 100, quiet: h.quiet}
		}
		if h.quiet < heapGone {
			kept = append(kept, h)
		}
	}
	g.heaps = kept
}

func (g *Game) heapAt(x, y int) *heap {
	for i := range g.heaps {
		h := &g.heaps[i]
		if dx, dy := x-h.x0, y-h.y0; max(dx, -dx, dy, -dy) <= heapWide {
			return h
		}
	}
	g.heaps = append(g.heaps, heap{x0: x, y0: y})
	return &g.heaps[len(g.heaps)-1]
}

// unpaid is what the heaps would give now, for a world being saved.
func (g *Game) unpaid() int {
	n := 0
	for i := range g.heaps {
		n += g.heaps[i].worth / 100
	}
	return n
}
