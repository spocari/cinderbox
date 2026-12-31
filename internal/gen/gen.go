// Package gen makes the world's chunks from a seed.
//
// A chunk depends on the seed, the world's Spec and its own place, on nothing
// else: not on what was made before, nor on the machine. Players who share a
// seed and the rules therefore see the same land without sending any of it.
// To keep it so, products are rounded (float64(a*b)) before they are added:
// some processors would otherwise fuse the two and round differently.
//
// Hardly anything here may move once it is made, or every chunk would come with
// changes of its own: liquids lie flat and closed in, and what sticks out is
// within its material's reach. TestGeneratedLandIsStill checks it.
package gen

import (
	"math"
	"sync"

	"cinderbox/internal/sim"
)

// Hills is one layer of noise in the height of the land.
type Hills struct {
	Scale  float64 `json:"scale"`  // voxels from one hill to the next
	Amount float64 `json:"amount"` // voxels up and down
	Ridge  bool    `json:"ridge"`  // sharp crests in place of round tops
}

// Layer is ground of one material, so many voxels thick.
type Layer struct {
	Mat   sim.Mat
	Thick int
}

// Vein is a material in patches underground.
type Vein struct {
	Mat      sim.Mat
	Scale    float64
	Above    float64 // where the noise, -1 to 1, is above this
	From, To int     // heights
}

// Stamp is a small thing made of voxels: a tree, a hut.
type Stamp struct {
	W, D, H int
	Cells   []int16 // sim.Mat, or -1 where the stamp has nothing
}

// Things are stamps strewn over the land.
type Things struct {
	Name   string
	Stamps []Stamp
	Every  int     // one in each square so many voxels wide...
	Chance float64 // ...at most, with this chance
	On     [sim.MaxMaterials]bool
	Sink   int     // voxels below the ground its lowest layer is
	Soft   bool    // fills only air
	Patch  float64 // voxels between patches where they are frequent; 0: everywhere the same
	In     In      // the regions they are in
}

// Spec is what the land of a world is like. One with Regions takes Base, Hills,
// Layers, Shore and Peak from them.
type Spec struct {
	Base   float64
	Hills  []Hills
	Layers []Layer // from the top down; the last goes on to the bottom
	Sea    int     // height water stands at
	Water  sim.Mat
	Shore  sim.Mat // instead of the top layers near and under the sea; Air: none
	Beach  int     // how far above the sea the shore goes
	Peak   sim.Mat // instead of the top layer from PeakAt on; Air: none
	PeakAt int
	Caves  float64 // how wide caves are; 0: none
	CaveOf float64 // voxels from one cave to the next
	Deep   sim.Mat // what lies in caves up to DeepTo
	DeepTo int
	Veins  []Vein
	Things []Things
	Towns  Towns

	Regions Regions
}

// MaxStamp is how wide a stamp can be: it may reach into the next chunk, not
// further.
const MaxStamp = sim.ChunkSize

// World generates the chunks of one world.
type World struct {
	Spec *Spec
	Seed uint32

	sites sync.Map // towns, once worked out: *Site by square
}

// Hash is a well mixed number for a place.
func Hash(seed uint32, x, y, z int32) uint32 {
	h := seed*0x9e3779b1 ^ uint32(x)*0x85ebca77 ^ uint32(y)*0xc2b2ae3d ^ uint32(z)*0x27d4eb2f
	h ^= h >> 15
	h *= 0x2c1b3c6d
	h ^= h >> 12
	h *= 0x297a2d39
	return h ^ h>>15
}

// Noise is smooth between whole numbers, from -1 to 1.
func Noise(seed uint32, x, y, z float64) float64 {
	fx, fy, fz := math.Floor(x), math.Floor(y), math.Floor(z)
	ix, iy, iz := int32(int64(fx)), int32(int64(fy)), int32(int64(fz))
	s := func(t float64) float64 { return float64(t*t) * (3 - float64(2*t)) }
	mix := func(a, b, t float64) float64 { return a + float64((b-a)*t) }
	at := func(i, j, k int32) float64 { return float64(Hash(seed, ix+i, iy+j, iz+k))/(1<<31) - 1 }
	u, v, w := s(x-fx), s(y-fy), s(z-fz)
	plane := func(k int32) float64 {
		return mix(mix(at(0, 0, k), at(1, 0, k), u), mix(at(0, 1, k), at(1, 1, k), u), v)
	}
	if w == 0 {
		return plane(0)
	}
	return mix(plane(0), plane(1), w)
}

// Top is the height of the land in a column: its highest voxel, without
// water, caves and things.
func (g *World) Top(x, y int) int { return g.level(x, y, g.raw(x, y)) }

// land is Top, and the region whose ground is there.
func (g *World) land(x, y int) (top, region int) {
	if len(g.Spec.Regions.Kinds) == 0 {
		return g.Top(x, y), 0
	}
	n := g.around(x, y)
	return g.level(x, y, g.height(x, y, &n)), n.region
}

// level makes room for towns in land that would be so high.
func (g *World) level(x, y int, h float64) int {
	if s := g.TownAt(x, y); s != nil {
		d := off(x-s.X, y-s.Y) - (s.Radius+moat)*inTown
		if d <= 0 {
			return s.High
		}
		t := float64(d) / float64((s.reach-s.Radius-moat)*inTown)
		t = float64(t*t) * (3 - float64(2*t))
		h = float64(s.High) + 0.5 + float64((h-float64(s.High)-0.5)*t)
	}
	return int(min(max(h, 2), sim.Height-4))
}

// raw is the height the land would have without towns.
func (g *World) raw(x, y int) float64 {
	if len(g.Spec.Regions.Kinds) > 0 {
		n := g.around(x, y)
		return g.height(x, y, &n)
	}
	return g.hills(g.Seed, g.Spec.Base, g.Spec.Hills, x, y)
}

func (g *World) hills(seed uint32, h float64, hills []Hills, x, y int) float64 {
	for i := range hills {
		l := &hills[i]
		n := Noise(seed+uint32(i)*101, float64(x)/l.Scale, float64(y)/l.Scale, 0)
		if l.Ridge {
			n = 1 - float64(2*math.Abs(n))
		}
		h += float64(n * l.Amount)
	}
	return h
}

// Start is dry land near 0, 0, for players to begin on.
func (g *World) Start() (x, y int) {
	const step = 16
	for r := range 60 { // squares around the middle, wider and wider
		for i := -r; i <= r; i++ {
			for _, c := range [4][2]int{{i, -r}, {i, r}, {-r, i}, {r, i}} {
				if x, y := c[0]*step, c[1]*step; g.Top(x, y) > g.Spec.Sea+g.Spec.Beach+1 && g.TownAt(x, y) == nil {
					return x, y
				}
			}
		}
	}
	return 0, 0
}

// ground is the material of the land in a column at a depth below its top.
func (g *World) ground(x, y, top, region, depth int) sim.Mat {
	s := g.Spec
	if len(s.Regions.Kinds) > 0 {
		return g.soil(&s.Regions.Kinds[region], x, y, top, depth)
	}
	if s.Shore != sim.Air && top <= s.Sea+s.Beach && depth < 4 {
		return s.Shore
	}
	if s.Peak != sim.Air && top >= s.PeakAt && depth < 2 {
		return s.Peak
	}
	return layer(s.Layers, depth)
}

func layer(l []Layer, depth int) sim.Mat {
	for i := range l {
		if depth < l[i].Thick {
			return l[i].Mat
		}
		depth -= l[i].Thick
	}
	return l[len(l)-1].Mat
}

// How much lower than wide caves and veins are.
const caveFlat, veinFlat = 0.6, 0.8

// lattice is noise worked out at every fourth voxel and filled in between.
const lattice = 4

type field [sim.ChunkSize/lattice + 1][sim.ChunkSize/lattice + 1][sim.Height/lattice + 1]float64

func (f *field) fill(seed uint32, bx, by int, scale, flat float64, high int) {
	for i := range f {
		for j := range f[i] {
			for k := range min(high/lattice+2, len(f[i][j])) {
				f[i][j][k] = Noise(seed, float64(bx+i*lattice)/scale, float64(by+j*lattice)/scale, float64(k*lattice)/float64(scale*flat))
			}
		}
	}
}

func (f *field) at(x, y, z int) float64 {
	i, j, k := x/lattice, y/lattice, z/lattice
	u, v, w := float64(x%lattice)/lattice, float64(y%lattice)/lattice, float64(z%lattice)/lattice
	mix := func(a, b, t float64) float64 { return a + float64((b-a)*t) }
	p := func(k int) float64 {
		return mix(mix(f[i][j][k], f[i+1][j][k], u), mix(f[i][j+1][k], f[i+1][j+1][k], u), v)
	}
	return mix(p(k), p(k+1), w)
}

// Generate makes a chunk. It is a sim.Generator.
func (g *World) Generate(at sim.At, out *[sim.ChunkVoxels]sim.Mat) {
	const n = sim.ChunkSize
	s := g.Spec
	bx, by := at.X*n, at.Y*n
	clear(out[:])
	var tops [n * n]int
	high := 0
	for y := range n {
		for x := range n {
			t, region := g.land(bx+x, by+y)
			tops[y*n+x] = t
			high = max(high, t)
			out[sim.Index(x, y, 0)] = sim.Bedrock
			for z := 1; z <= t; z++ {
				out[sim.Index(x, y, z)] = g.ground(bx+x, by+y, t, region, t-z)
			}
			for z := t + 1; z <= s.Sea; z++ {
				out[sim.Index(x, y, z)] = s.Water
			}
		}
	}

	// Caves are where two noises are both near nothing: tunnels. They stay
	// well below the ground, so that no lake runs into one.
	const roof = 7
	// The most noise can change from one voxel to the next, so that what
	// keeps this far from a border can't touch it.
	slope := func(scale, flat float64) float64 { return 3 / (scale * flat) }
	var a, b, v field
	clearOf := 0.0
	if s.Caves > 0 {
		a.fill(g.Seed^0xca7e, bx, by, s.CaveOf, caveFlat, high)
		b.fill(g.Seed^0xca7e2, bx, by, s.CaveOf, caveFlat, high)
		clearOf = s.Caves + slope(s.CaveOf, caveFlat)
	}
	var taken [sim.ChunkVoxels]bool // by another vein, or next to one
	for i, vein := range s.Veins {
		v.fill(g.Seed+0x7e13+uint32(i)*977, bx, by, vein.Scale, veinFlat, high)
		margin := slope(vein.Scale, veinFlat)
		for y := range n {
			for x := range n {
				for z := max(1, vein.From-1); z <= min(vein.To+1, tops[y*n+x]-roof+1); z++ {
					p := sim.Index(x, y, z)
					k := v.at(x, y, z)
					if k <= vein.Above-margin || taken[p] {
						continue
					}
					taken[p] = true
					if k > vein.Above && z >= vein.From && z <= min(vein.To, tops[y*n+x]-roof) &&
						max(math.Abs(a.at(x, y, z)), math.Abs(b.at(x, y, z))) >= clearOf {
						out[p] = vein.Mat
					}
				}
			}
		}
	}
	if s.Caves > 0 {
		for y := range n {
			for x := range n {
				if g.pillar(bx+x, by+y) {
					continue
				}
				for z := 2; z <= tops[y*n+x]-roof; z++ {
					if math.Abs(a.at(x, y, z)) < s.Caves && math.Abs(b.at(x, y, z)) < s.Caves {
						m := sim.Air
						if z <= s.DeepTo {
							m = s.Deep
						}
						out[sim.Index(x, y, z)] = m
					}
				}
			}
		}
	}
	for i := range s.Things {
		g.strew(i, &s.Things[i], bx, by, out)
	}
	g.build(bx, by, &tops, false, out)
}

// Built gives the voxels of a chunk that belong to something people built, one
// bit each by number, or nil if there are none. What is soft grew there, and
// streets don't count.
func (g *World) Built(at sim.At) []uint64 {
	const n = sim.ChunkSize
	var out [sim.ChunkVoxels]sim.Mat
	bx, by := at.X*n, at.Y*n
	for i := range g.Spec.Things {
		if t := &g.Spec.Things[i]; !t.Soft {
			g.strew(i, t, bx, by, &out)
		}
	}
	var tops [n * n]int // no ground, so nothing gets paved
	g.build(bx, by, &tops, true, &out)
	var bits []uint64
	for i, m := range out {
		if m != sim.Air {
			if bits == nil {
				bits = make([]uint64, sim.ChunkVoxels/64)
			}
			bits[i>>6] |= 1 << (i & 63)
		}
	}
	return bits
}

// pillar reports whether a cave leaves a column standing here, so that no
// roof is wider than rock can span.
func (g *World) pillar(x, y int) bool {
	const every = 11
	gx, gy := floor(x, every), floor(y, every)
	h := Hash(g.Seed^0x9177a4, int32(gx), int32(gy), 0)
	dx, dy := x-gx*every-3-int(h%3), y-gy*every-3-int(h>>8%3)
	return max(dx, -dx) <= 1 && max(dy, -dy) <= 1 && dx*dy == 0
}

// Prune takes away what isn't joined to the stamp's lowest part, from the
// height given down: it would only fall.
func (s *Stamp) Prune(below int) {
	seen := make([]bool, len(s.Cells))
	var next []int
	visit := func(x, y, z int) {
		if x < 0 || y < 0 || z < 0 || x >= s.W || y >= s.D || z >= s.H {
			return
		}
		if i := x + s.W*(y+s.D*z); !seen[i] && s.Cells[i] > 0 {
			seen[i] = true
			next = append(next, i)
		}
	}
	for i := range s.W * s.D * min(below, s.H) {
		visit(i%s.W, i/s.W%s.D, i/s.W/s.D)
	}
	for len(next) > 0 {
		i := next[len(next)-1]
		next = next[:len(next)-1]
		x, y, z := i%s.W, i/s.W%s.D, i/s.W/s.D
		visit(x+1, y, z)
		visit(x-1, y, z)
		visit(x, y+1, z)
		visit(x, y-1, z)
		visit(x, y, z+1)
		visit(x, y, z-1)
	}
	for i := range s.Cells {
		if s.Cells[i] > 0 && !seen[i] {
			s.Cells[i] = -1
		}
	}
}

// clear0 keeps things off the middle of the world, where players start.
const clear0 = 12

func (g *World) strew(k int, t *Things, bx, by int, out *[sim.ChunkVoxels]sim.Mat) {
	if len(t.Stamps) == 0 {
		return
	}
	const reach = MaxStamp/2 + 1
	for gy := floor(by-reach, t.Every); gy <= floor(by+sim.ChunkSize+reach, t.Every); gy++ {
		for gx := floor(bx-reach, t.Every); gx <= floor(bx+sim.ChunkSize+reach, t.Every); gx++ {
			x, y, ok := g.anchor(k, gx, gy)
			if !ok || g.crowded(k, x, y) {
				continue
			}
			h := func(i int32) uint32 { return Hash(g.thingSeed(k), int32(gx), int32(gy), i) }
			g.stamp(&t.Stamps[h(3)%uint32(len(t.Stamps))], int(h(4)&3), x-bx, y-by, g.Top(x, y)+1-t.Sink, t.Soft, out)
		}
	}
}

func (g *World) thingSeed(k int) uint32 { return g.Seed ^ uint32(k+1)*0x51ed270b }

// anchor says whether thing k stands in a square of its grid, and where.
func (g *World) anchor(k, gx, gy int) (x, y int, ok bool) {
	t := &g.Spec.Things[k]
	seed := g.thingSeed(k)
	h := func(i int32) uint32 { return Hash(seed, int32(gx), int32(gy), i) }
	x, y = gx*t.Every+int(h(0)%uint32(t.Every)), gy*t.Every+int(h(1)%uint32(t.Every))
	chance := t.Chance
	if t.Patch > 0 {
		chance *= min(1, max(0, 0.15+float64(2*Noise(seed, float64(x)/t.Patch, float64(y)/t.Patch, 0))))
	}
	if float64(h(2)>>8)/(1<<24) >= chance || max(x, -x, y, -y) < clear0 {
		return 0, 0, false
	}
	if s := g.TownAt(x, y); s != nil && !s.clear(x, y, t.wide()) {
		return 0, 0, false
	}
	top, region := g.land(x, y)
	if top <= g.Spec.Sea || !t.In.Has(region) || !t.On[g.ground(x, y, top, region, 0)] {
		return 0, 0, false
	}
	if !t.Soft { // what is built wants level, dry ground
		r := t.wide() / 2
		for _, c := range [8][2]int{{-r, -r}, {0, -r}, {r, -r}, {-r, 0}, {r, 0}, {-r, r}, {0, r}, {r, r}} {
			if n := g.Top(x+c[0], y+c[1]); n <= g.Spec.Sea || n-top > t.Sink-1 || top-n > t.Sink-1 {
				return 0, 0, false
			}
		}
	}
	return x, y, true
}

func (t *Things) wide() int {
	w := 0
	for i := range t.Stamps {
		w = max(w, t.Stamps[i].W, t.Stamps[i].D)
	}
	return w
}

// crowded reports whether something built stands where thing k would.
func (g *World) crowded(k, x, y int) bool {
	t := &g.Spec.Things[k]
	for j := range g.Spec.Things {
		o := &g.Spec.Things[j]
		if o.Soft || j == k || !t.Soft && j > k {
			continue
		}
		r := (t.wide()+o.wide())/2 + 1
		for gy := floor(y-r, o.Every); gy <= floor(y+r, o.Every); gy++ {
			for gx := floor(x-r, o.Every); gx <= floor(x+r, o.Every); gx++ {
				if ox, oy, ok := g.anchor(j, gx, gy); ok && max(ox-x, x-ox) <= r && max(oy-y, y-oy) <= r {
					return true
				}
			}
		}
	}
	return false
}

func floor(a, b int) int {
	if a < 0 {
		return -((-a + b - 1) / b)
	}
	return a / b
}

// stamp puts a stamp's middle at (x, y), counted from the chunk's corner,
// turned by quarters.
func (g *World) stamp(s *Stamp, turn, x, y, z int, soft bool, out *[sim.ChunkVoxels]sim.Mat) {
	w, d := s.W, s.D
	if turn&1 != 0 {
		w, d = d, w
	}
	x, y = x-w/2, y-d/2
	for j := max(0, -y); j < min(d, sim.ChunkSize-y); j++ {
		for i := max(0, -x); i < min(w, sim.ChunkSize-x); i++ {
			si, sj := i, j
			switch turn {
			case 1:
				si, sj = j, s.D-1-i
			case 2:
				si, sj = s.W-1-i, s.D-1-j
			case 3:
				si, sj = s.W-1-j, i
			}
			for k := max(0, 1-z); k < min(s.H, sim.Height-z); k++ {
				m := s.Cells[si+s.W*(sj+s.D*k)]
				if m < 0 {
					continue
				}
				p := &out[sim.Index(x+i, y+j, z+k)]
				if !soft || *p == sim.Air {
					*p = sim.Mat(m)
				}
			}
		}
	}
}
