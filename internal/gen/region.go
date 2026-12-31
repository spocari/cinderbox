package gen

import (
	"math"

	"cinderbox/internal/sim"
)

// Regions: stretches of a world with land of their own, such as a desert or
// mountains. A world without them is the same everywhere.
//
// The world is cut into squares with one point in each, which belongs to a
// region by chance; a column belongs to the nearest point, seen through some
// noise so that borders wind. Near a border the heights of both sides are
// mixed, while the ground is of one or the other.

// Regions are the regions of a world.
type Regions struct {
	Apart float64 // voxels from one point to the next, about
	Blend float64 // voxels over which heights go over into each other; at most MaxBlend of Apart
	Kinds []Region
}

// MaxBlend is what part of Apart heights may be mixed over: with more, points
// too far away to be looked at would count.
const MaxBlend = 0.18

// Region is one kind of land.
type Region struct {
	Name   string
	Share  float64 // how frequent it is beside the others
	Base   float64
	Hills  []Hills
	Layers []Layer
	Shore  sim.Mat // as in Spec
	Peaks  []Peak  // upwards
}

// Peak is what the top layer is from a height on.
type Peak struct {
	Mat  sim.Mat
	From int
}

// In is a set of regions, one bit for each; none means all of them.
type In uint32

// Has reports whether a region is among them.
func (in In) Has(region int) bool { return in == 0 || in>>region&1 != 0 }

// near is what a column has of regions.
type near struct {
	region int        // whose ground it has
	kind   [9]int     // of the points around
	weight [9]float64 // of their heights; they don't add up to 1
}

// kindOf is the region the point of a square belongs to.
func (g *World) kindOf(gx, gy int32) int {
	l := g.Spec.Regions.Kinds
	sum := 0.0
	for i := range l {
		sum += l[i].Share
	}
	at := float64(float64(Hash(g.Seed^0x4e610, gx, gy, 0)>>8) / (1 << 24) * sum)
	for i := range l {
		if at -= l[i].Share; at < 0 {
			return i
		}
	}
	return len(l) - 1
}

// bent is where a column is among the squares, whose sides are 1 long, pushed
// about by noise.
func (g *World) bent(x, y int) (px, py float64) {
	apart := g.Spec.Regions.Apart
	bend := func(i uint32, scale float64) float64 {
		return Noise(g.Seed^0x4e610+i, float64(x)/scale, float64(y)/scale, 0)
	}
	px = float64(x)/apart + float64(0.12*bend(1, apart/4)) + float64(0.03*bend(2, apart/16))
	py = float64(y)/apart + float64(0.12*bend(3, apart/4)) + float64(0.03*bend(4, apart/16))
	return px, py
}

// point is the point of a square. It is in the middle half of it, so that none
// outside the nine around a place is within MaxBlend of being the nearest.
func (g *World) point(gx, gy int32) (x, y float64) {
	in := func(k int32) float64 {
		return 0.25 + float64(0.5*float64(Hash(g.Seed^0x4e610, gx, gy, k)>>8)/(1<<24))
	}
	return float64(gx) + in(1), float64(gy) + in(2)
}

// around looks at the points near a column.
func (g *World) around(x, y int) (out near) {
	r := &g.Spec.Regions
	seed := g.Seed ^ 0x4e610
	px, py := g.bent(x, y)
	cx, cy := int32(int64(math.Floor(px))), int32(int64(math.Floor(py)))
	var d [9]float64
	least, first := math.Inf(1), math.Inf(1)
	for i := range int32(9) {
		gx, gy := cx+i%3-1, cy+i/3-1
		dx, dy := g.point(gx, gy)
		dx, dy = dx-px, dy-py
		d[i] = math.Sqrt(float64(dx*dx) + float64(dy*dy))
		out.kind[i] = g.kindOf(gx, gy)
		least = min(least, d[i])
		// The ground's border is ragged: some voxels stray over it.
		if ragged := d[i] + float64(6/r.Apart*float64(Hash(seed, int32(x), int32(y), int32(out.kind[i])+9)>>8)/(1<<24)); ragged < first {
			first, out.region = ragged, out.kind[i]
		}
	}
	for i := range d {
		if t := 1 - (d[i]-least)*r.Apart/r.Blend; t > 0 {
			out.weight[i] = float64(t*t) * (3 - float64(2*t))
		}
	}
	return out
}

// height is what the land of the regions around makes of a column.
func (g *World) height(x, y int, n *near) float64 {
	var weight [32]float64 // by region, so that each is worked out once
	for i, k := range n.kind {
		weight[k] += n.weight[i]
	}
	h, sum := 0.0, 0.0
	for k := range g.Spec.Regions.Kinds {
		if w := weight[k]; w > 0 {
			r := &g.Spec.Regions.Kinds[k]
			h += float64(w * g.hills(g.Seed+uint32(k)*7919, r.Base, r.Hills, x, y))
			sum += w
		}
	}
	return h / sum
}

// RegionAt is the region whose ground a column has, by its number in the
// Spec; 0 in a world without any.
func (g *World) RegionAt(x, y int) int {
	if len(g.Spec.Regions.Kinds) == 0 {
		return 0
	}
	n := g.around(x, y)
	return n.region
}

// soil is the material of a region's land at a depth below its top.
func (g *World) soil(r *Region, x, y, top, depth int) sim.Mat {
	s := g.Spec
	if r.Shore != sim.Air && top <= s.Sea+s.Beach && depth < 4 {
		return r.Shore
	}
	if len(r.Peaks) > 0 && depth < 2 {
		at := top - int(Hash(g.Seed^0x9ea4, int32(x), int32(y), 0)%3) // no line around a mountain
		for i := len(r.Peaks) - 1; i >= 0; i-- {
			if at >= r.Peaks[i].From {
				return r.Peaks[i].Mat
			}
		}
	}
	return layer(r.Layers, depth)
}
