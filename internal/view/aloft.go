package view

import (
	"cinderbox/internal/sim"
)

// Voxels in flight, debris and falling pieces, get the light that the same
// voxels would have as land. The world only says where each is, so what covers
// it and what shades it is found by their places.

// aloft is that light, worked out anew for each picture.
type aloft struct {
	cells []uint64 // a hash table of the places taken; 0 is free
	cols  []column // and one of the columns
	tones []tones
	glows []glow         // of what shines, as a chunk has them
	near  map[uint64]int // which of them, by blocks of 8 x 8 x 8
}

// column is the highest voxel in flight at an x and y that casts a shadow.
type column struct {
	key uint64
	top int32
}

// tones are a voxel's colours: its top and its sides.
type tones struct{ top, side [3]int32 }

// key makes one number of a place, never 0. Places some million voxels apart
// share one, but aren't loaded together.
func key(x, y, z int) uint64 {
	return 1<<63 | uint64(x&0xfffff)<<40 | uint64(y&0xfffff)<<20 | uint64(z&0xfffff)
}

// slotOf is where to begin to look for a key in a table of a power of two.
func slotOf(k uint64, size int) int { return int(k*0x9e3779b97f4a7c15>>32) & (size - 1) }

func (a *aloft) has(x, y, z int) bool {
	k := key(x, y, z)
	for i := slotOf(k, len(a.cells)); ; i = (i + 1) & (len(a.cells) - 1) {
		if a.cells[i] == k {
			return true
		}
		if a.cells[i] == 0 {
			return false
		}
	}
}

// col is the place in the table for a column, taken or free.
func (a *aloft) col(x, y int) *column {
	k := key(x, y, 0)
	for i := slotOf(k, len(a.cols)); ; i = (i + 1) & (len(a.cols) - 1) {
		if c := &a.cols[i]; c.key == k || c.key == 0 {
			return c
		}
	}
}

// holds reports whether a voxel is part of something, not a crumb: whether it
// has two neighbours or more.
func (a *aloft) holds(x, y, z int) bool {
	n := 0
	for _, o := range [6][3]int{{0, 0, -1}, {0, 0, 1}, {1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}} {
		if a.has(x+o[0], y+o[1], z+o[2]) {
			if n++; n == 2 {
				return true
			}
		}
	}
	return false
}

// light gives the tones of voxels in flight, in their order, and finds what
// glows. Only what hangs together casts shadows and light, or each crumb would.
func (a *aloft) light(t *terrain, all []sim.Debris) []tones {
	size := 256
	for size < 2*len(all) {
		size *= 2
	}
	if len(a.cells) < size {
		a.cells, a.cols = make([]uint64, size), make([]column, size)
	}
	clear(a.cells)
	clear(a.cols)
	a.tones, a.glows = a.tones[:0], a.glows[:0]
	if a.near == nil {
		a.near = map[uint64]int{}
	}
	clear(a.near)
	for i := range all {
		d := &all[i]
		if !t.opaque[d.Cell.Mat()%sim.MaxMaterials] {
			continue
		}
		k := key(int(d.X>>16), int(d.Y>>16), int(d.Z>>16))
		at := slotOf(k, len(a.cells))
		for a.cells[at] != 0 && a.cells[at] != k {
			at = (at + 1) & (len(a.cells) - 1)
		}
		a.cells[at] = k
	}
	for i := range all {
		d := &all[i]
		x, y, z := int(d.X>>16), int(d.Y>>16), int(d.Z>>16)
		if t.opaque[d.Cell.Mat()%sim.MaxMaterials] && a.holds(x, y, z) {
			c := a.col(x, y)
			if c.key == 0 {
				*c = column{key(x, y, 0), int32(z)}
			}
			c.top = max(c.top, int32(z))
		}
	}
	var p *patch
	for i := range all {
		d := &all[i]
		x, y, z := int(d.X>>16), int(d.Y>>16), int(d.Z>>16)
		if at := sim.ChunkOf(x, y); p == nil || p.c.At != at {
			p = t.patches[at]
		}
		covered := a.has(x, y, z+1)
		shut := func(dx, dy int) bool { // a side, as for land: see terrain.layer
			return a.has(x+dx, y+dy, z) && (!covered || a.has(x+dx, y+dy, z+1))
		}
		side := sideLight(shut(1, 0), shut(-1, 0), shut(0, 1), shut(0, -1))
		top := int32(256)
		if covered {
			top = side + 10
		} else {
			for _, o := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				if a.has(x+o[0], y+o[1], z+1) {
					top -= 16
				}
			}
		}
		dark := p != nil && !p.fresh && z < int(p.shade[y&(tile-1)*tile+x&(tile-1)])
		for k := 1; k <= sunSteps && !dark; k++ {
			c := a.col(x-k*sunX, y-k*sunY)
			dark = c.key != 0 && z < int(c.top)-k*sunDrop
		}
		m := &t.mats[d.Cell.Mat()%sim.MaxMaterials]
		tint, up := daylight(dark), height(z)
		var out tones
		for q, c := range m.col[d.Cell.Tint()&15] {
			lt := tint[q] * up >> 8
			ls, lp := side*lt>>8, top*lt>>8
			if m.glow > 0 {
				ls, lp = max(ls, m.glow), max(lp, m.glow+20)
			}
			out.side[q], out.top[q] = min(255, c*ls>>8), min(255, c*lp>>8)
		}
		a.tones = append(a.tones, out)
		if m.glow >= 60 && !covered && a.holds(x, y, z) {
			k := key(x>>3, y>>3, z>>3)
			at, ok := a.near[k]
			if !ok {
				at = len(a.glows)
				a.near[k] = at
				a.glows = append(a.glows, glow{})
			}
			g, f := &a.glows[at], float32(m.glow)/255/255
			g.x, g.y, g.z = g.x+float64(d.X)/65536, g.y+float64(d.Y)/65536, g.z+float64(d.Z)/65536-0.5
			g.r, g.g, g.b = g.r+float32(m.col[0][0])*f, g.g+float32(m.col[0][1])*f, g.b+float32(m.col[0][2])*f
			g.n++
		}
	}
	for i := range a.glows {
		g := &a.glows[i]
		n := float64(g.n)
		*g = glow{g.x / n, g.y / n, g.z / n, g.r / g.n, g.g / g.n, g.b / g.n, g.n}
	}
	return a.tones
}
