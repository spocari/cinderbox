// Package sim is the voxel world: a cellular automaton in which every voxel
// looks at its neighbours, and a few things that act on it from outside
// (blasts, thrown debris).
//
// The world has no edge. It is made of chunks, columns of voxels from the
// bedrock to the sky, that a Generator makes from a seed. Chunks come and go
// as they are needed; what was changed in one is kept as a Delta over what
// the generator makes, never as a copy of the chunk.
//
// The package knows nothing of drawing, input, sound, files or scripts. The
// same rules, seed and calls give the same world on every platform: it uses
// whole numbers and no clock, and each chunk draws its random numbers from
// the seed, the tick and its own place, so that they don't depend on which
// other chunks are loaded.
package sim

import (
	"cmp"
	"slices"
)

// Sizes of the world. Changing them makes kept worlds unreadable.
const (
	ChunkBits  = 5
	ChunkSize  = 1 << ChunkBits // voxels along x and y
	Height     = 64             // voxels along z
	RegionBits = 4
	RegionSize = 1 << RegionBits // chunks along x and y

	ChunkVoxels = ChunkSize * ChunkSize * Height

	chunkMask = ChunkSize - 1
	yStep     = ChunkSize
	zStep     = ChunkSize * ChunkSize

	// A chunk sleeps and wakes in sections.
	secBits  = 4
	secSize  = 1 << secBits
	secMask  = secSize - 1
	secs     = ChunkSize / secSize
	secsHigh = Height / secSize
)

// Cell is one voxel: material, a byte the material's kind uses as it likes
// (solids: support; liquids: heading and drive), the step it last moved in,
// and a tint that travels with it so that the view can vary its colour.
type Cell uint32

const (
	auxShift   = 8
	stampShift = 16
	tintShift  = 24
	stampMask  = Cell(0xff << stampShift)
	auxMask    = Cell(0xff << auxShift)
	tintMask   = Cell(0xff << tintShift)
	held       = Cell(255 << auxShift) // fully supported
)

func (c Cell) Mat() Mat    { return Mat(c) }
func (c Cell) Aux() uint8  { return uint8(c >> auxShift) }
func (c Cell) Tint() uint8 { return uint8(c >> tintShift) }

func (c Cell) withAux(a uint8) Cell { return c&^auxMask | Cell(a)<<auxShift }

// box is the part of a section to step, inclusive; empty when x1 < x0.
type box struct{ x0, y0, z0, x1, y1, z1 int8 }

var noBox = box{secSize, secSize, secSize, -1, -1, -1}

func (b *box) grow(x0, y0, z0, x1, y1, z1 int8) {
	b.x0, b.y0, b.z0 = min(b.x0, x0), min(b.y0, y0), min(b.z0, z0)
	b.x1, b.y1, b.z1 = max(b.x1, x1), max(b.y1, y1), max(b.z1, z1)
}

// At is a chunk's place, counted in chunks. Chunk (0, 0) has the voxels from
// 0 to 31, chunk (-1, -1) those from -32 to -1.
type At struct{ X, Y int }

// Region is the place of the region a chunk is in, and the chunk's number in it.
func (a At) Region() (r At, i int) {
	return At{a.X >> RegionBits, a.Y >> RegionBits}, a.X&(RegionSize-1) | a.Y&(RegionSize-1)<<RegionBits
}

// ChunkOf is the chunk that has a voxel.
func ChunkOf(x, y int) At { return At{x >> ChunkBits, y >> ChunkBits} }

// Index is a voxel's number in its chunk. Only x, y within the chunk count.
func Index(x, y, z int) int { return x&chunkMask | y&chunkMask<<ChunkBits | z<<(2*ChunkBits) }

// Generator makes chunks as they are before anything happens to them. It
// must give the same for the same seed and place, whatever was asked before,
// and only bedrock in layer 0.
type Generator interface {
	Generate(at At, out *[ChunkVoxels]Mat)
}

// Chunk is a loaded chunk: every voxel of a column of the world.
type Chunk struct {
	At
	cells     [ChunkVoxels + zStep]Cell // and a layer of sky
	base      [ChunkVoxels]Mat          // as generated
	near      [9]*Chunk                 // itself and those around it; wall where there is none
	whole     bool                      // all of near are there, so it can be stepped
	next, cur [secs * secs * secsHigh]box
	busy      bool   // next isn't empty
	drawn     uint64 // the layers that look different now
	touched   []uint64
	writes    bool      // something was written since the last Changes
	news      bool      // and since the last TakeNews
	edited    bool      // something was written since it was loaded
	looks     [][3]int8 // places to look at for balance
	asked     uint32    // the tick a piece was last looked for that is cut off
	calm      uint32    // the tick from which to look for balance again
	proven    uint32    // the tick from which to doubt it again
}

// World is the chunks that are loaded.
type World struct {
	Rules *Rules
	Seed  uint64
	Tick  uint32

	// RandomTicks is how many voxels of each loaded chunk a step gives a
	// chance to run their slow reactions.
	RandomTicks int

	gen    Generator
	chunks map[At]*Chunk
	order  []*Chunk // by place, so that the order never varies
	wall   *Chunk   // stands in for chunks that aren't there
	last   *Chunk   // the last one found
	spare  []*Chunk

	stamp Cell // this step's, in place
	rng   uint64

	debris []Debris
	blasts []pending
	events []Event

	bodies  []*Body // rigid pieces on their way
	mark    []uint8 // what is in found, by boxIndex
	found   []int32 // the piece last looked for
	feet    []foot  // what it stands on
	grid    []int32 // for plot
	hits    []contact
	undo    []undo
	pretend bool // write to undo afterwards
	flying  []Debris

	fronts []*front  // great blasts under way
	room   [][]int32 // for the next ones
	reach  []int32   // a blast's energy, voxel by voxel
	shells map[int][]shellCell

	// Counts for whoever measures.
	Stepped int // voxels looked at in the last step
	Awake   int // sections awake in the last step
}

// EventKind says what an Event is about.
type EventKind uint8

const (
	EvBlast   EventKind = iota // Power
	EvReact                    // Mat is what A became
	EvCrumble                  // a solid lost its support
	EvLand                     // debris came to rest
	EvCrash                    // a rigid piece struck something; Power is how hard
)

// Event is something that happened, for sound and light.
type Event struct {
	Kind    EventKind
	Mat     Mat
	Power   int
	X, Y, Z int
}

// New makes a world with nothing loaded.
func New(r *Rules, gen Generator, seed uint64) *World {
	w := &World{Rules: r, Seed: seed, gen: gen, RandomTicks: 16, chunks: map[At]*Chunk{}, shells: map[int][]shellCell{}}
	w.wall = &Chunk{}
	for i := range w.wall.cells {
		w.wall.cells[i] = Cell(Unloaded) | held
	}
	for i := range w.wall.near {
		w.wall.near[i] = w.wall
	}
	w.last = w.wall
	w.stamp = 1 << stampShift
	w.chance(0, 0, 0)
	return w
}

// mix scrambles a number well.
func mix(x uint64) uint64 {
	x = (x ^ x>>30) * 0xbf58476d1ce4e5b9
	x = (x ^ x>>27) * 0x94d049bb133111eb
	return x ^ x>>31
}

// chance starts the random numbers over for a place in this tick.
func (w *World) chance(x, y int, what uint64) {
	w.rng = mix(mix(mix(w.Seed^what*0x9e3779b97f4a7c15)+uint64(int64(x)))+uint64(int64(y))) ^ mix(uint64(w.Tick)+0x632be59bd9b4e019)
	if w.rng == 0 {
		w.rng = 1
	}
}

// Rand is the next random number.
func (w *World) Rand() uint32 {
	x := w.rng
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	w.rng = x
	return uint32(x >> 32)
}

func (w *World) roll(c Chance) bool { return Chance(w.Rand()>>16) < c }

// RandN is a random number from 0 up to n, n left out.
func (w *World) RandN(n int) int { return int(uint64(w.Rand()) * uint64(n) >> 32) }

// tintAt is the tint a voxel gets when it is generated or loaded.
func tintAt(x, y, z int) Cell {
	h := uint32(x)*0x85ebca77 ^ uint32(y)*0xc2b2ae3d ^ uint32(z)*0x27d4eb2f
	h ^= h >> 15
	h *= 0x2c1b3c6d
	return Cell(h>>24) << tintShift
}

// Load brings in a chunk: generated, with a delta over it. A chunk that is
// loaded already stays as it is.
func (w *World) Load(at At, d Delta) *Chunk {
	if c := w.chunks[at]; c != nil {
		return c
	}
	var c *Chunk
	if n := len(w.spare); n > 0 {
		c, w.spare = w.spare[n-1], w.spare[:n-1]
		clear(c.touched)
	} else {
		c = &Chunk{touched: make([]uint64, ChunkVoxels/64)}
	}
	c.At = at
	c.drawn, c.busy, c.writes, c.news, c.edited, c.whole = ^uint64(0), false, false, false, false, false
	c.looks, c.asked, c.calm, c.proven = c.looks[:0], 0, 0, 0
	for i := range c.next {
		c.next[i], c.cur[i] = noBox, noBox
	}
	w.gen.Generate(at, &c.base)
	bx, by := at.X<<ChunkBits, at.Y<<ChunkBits
	for i, m := range c.base {
		if m == Air {
			c.cells[i] = 0
			continue
		}
		c.cells[i] = Cell(m) | tintAt(bx+i&chunkMask, by+i>>ChunkBits&chunkMask, i>>(2*ChunkBits))
		if w.Rules.Materials[m].Kind == Solid {
			c.cells[i] |= held
		}
	}
	for i := ChunkVoxels; i < len(c.cells); i++ {
		c.cells[i] = Cell(Sky)
	}
	w.chunks[at] = c
	i, _ := slices.BinarySearchFunc(w.order, at, func(a *Chunk, b At) int {
		return cmp.Or(cmp.Compare(a.Y, b.Y), cmp.Compare(a.X, b.X))
	})
	w.order = slices.Insert(w.order, i, c)
	w.link(c, c)

	for _, e := range d {
		i := int(e.I)
		x, y, z := i&chunkMask, i>>ChunkBits&chunkMask, i>>(2*ChunkBits)
		v := Cell(e.M)
		if e.M != Air {
			v |= tintAt(bx+x, by+y, z)
			if w.Rules.Materials[e.M].Kind == Solid {
				v |= held
			}
		}
		c.cells[i] = v
		c.wake(x, y, z)
	}
	c.edited = len(d) > 0
	// Solids start as held up. What doesn't rest on something works out
	// how far it is from what does, starting now.
	for i := zStep; i < ChunkVoxels; i++ {
		v := c.cells[i]
		if m := &w.Rules.Materials[v.Mat()]; m.Kind == Solid && m.Reach < 255 {
			if k := w.Rules.Materials[c.cells[i-zStep].Mat()].Kind; k != Solid && k != Powder {
				c.wake(i&chunkMask, i>>ChunkBits&chunkMask, i>>(2*ChunkBits))
			}
		}
	}
	// Things may have been about to cross from or to its neighbours.
	for k, n := range c.near {
		if n != w.wall && n != c && (n.edited || c.edited) {
			dx, dy := k%3-1, k/3-1
			c.wakeSide(dx, dy)
			n.wakeSide(-dx, -dy)
		}
	}
	return c
}

// link has a chunk and its neighbours know each other: to is the chunk, or
// the wall when it leaves.
func (w *World) link(c, to *Chunk) {
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			n := w.chunks[At{c.X + dx, c.Y + dy}]
			if dx == 0 && dy == 0 {
				n = to
			}
			if n == nil {
				n = w.wall
			}
			c.near[(dy+1)*3+dx+1] = n
			if n != w.wall {
				n.near[(1-dy)*3+1-dx] = to
				n.whole = !slices.Contains(n.near[:], w.wall)
			}
		}
	}
	c.whole = !slices.Contains(c.near[:], w.wall)
}

// Unload lets a chunk go and gives what was changed in it.
func (w *World) Unload(at At) Delta {
	c := w.chunks[at]
	if c == nil {
		return nil
	}
	w.putDown(at)
	d := c.Delta()
	delete(w.chunks, at)
	w.order = slices.DeleteFunc(w.order, func(o *Chunk) bool { return o == c })
	for _, k := range [4]int{1, 3, 5, 7} {
		c.near[k].drawn = ^uint64(0) // their sides show now
	}
	w.link(c, w.wall)
	if w.last == c {
		w.last = w.wall
	}
	w.spare = append(w.spare, c)
	return d
}

// Chunk is a loaded chunk, or nil.
func (w *World) Chunk(at At) *Chunk { return w.chunks[at] }

// Chunks are the loaded chunks, by place. The list is the world's own.
func (w *World) Chunks() []*Chunk { return w.order }

// find is the chunk with a voxel, or the wall.
func (w *World) find(x, y int) *Chunk {
	at := ChunkOf(x, y)
	if w.last.At == at && w.last != w.wall {
		return w.last
	}
	if c := w.chunks[at]; c != nil {
		w.last = c
		return c
	}
	return w.wall
}

// In reports whether a voxel is somewhere that is loaded.
func (w *World) In(x, y, z int) bool { return uint(z) < Height && w.find(x, y) != w.wall }

// Get is the voxel at a place.
func (w *World) Get(x, y, z int) Cell {
	switch {
	case z < 0:
		return Cell(Bedrock) | held
	case z >= Height:
		return Cell(Sky)
	}
	return w.find(x, y).cells[Index(x, y, z)]
}

// Set puts a material somewhere. Where nothing is loaded, and at the
// bedrock, it does nothing.
func (w *World) Set(x, y, z int, m Mat) {
	if c := w.find(x, y); c != w.wall && z > 0 && z < Height {
		c.put(x&chunkMask, y&chunkMask, z, w.fresh(m))
	}
}

// fresh is a new voxel of a material.
func (w *World) fresh(m Mat) Cell {
	if m == Air {
		return 0
	}
	c := Cell(m) | w.stamp | Cell(w.Rand()&0xff)<<tintShift
	switch k := &w.Rules.Materials[m]; k.Kind {
	case Solid:
		c |= held // its support settles by itself
	case Liquid:
		c |= Cell(uint32(k.Wander)<<2|w.Rand()&3) << auxShift
	}
	return c
}

// Row gives the voxels of a chunk along x, for whoever draws many.
func (c *Chunk) Row(y, z int) []Cell { return c.cells[y<<ChunkBits|z<<(2*ChunkBits):][:ChunkSize] }

// look finds a voxel up to a chunk's size outside a chunk.
func (c *Chunk) look(x, y, z int) (*Chunk, int) {
	if uint(x|y) < ChunkSize {
		return c, x | y<<ChunkBits | z<<(2*ChunkBits)
	}
	return c.near[(y>>ChunkBits+1)*3+x>>ChunkBits+1], x&chunkMask | y&chunkMask<<ChunkBits | z<<(2*ChunkBits)
}

func (c *Chunk) cell(x, y, z int) Cell {
	n, i := c.look(x, y, z)
	return n.cells[i]
}

// put writes a voxel, which may be in a neighbour, wakes what is around it
// and marks it as changed.
func (c *Chunk) put(x, y, z int, v Cell) {
	n, i := c.look(x, y, z)
	n.cells[i] = v
	n.redraw(x&chunkMask, y&chunkMask, z)
	n.touched[i>>6] |= 1 << (i & 63)
	n.writes, n.news, n.edited = true, true, true
	n.wake(x&chunkMask, y&chunkMask, z)
}

// redraw marks a voxel's layer as looking different. At a chunk's border that
// goes for the neighbour too: what was hidden there may show now.
func (c *Chunk) redraw(x, y, z int) {
	bit := uint64(1) << uint(z)
	c.drawn |= bit
	if x == 0 {
		c.near[3].drawn |= bit
	} else if x == chunkMask {
		c.near[5].drawn |= bit
	}
	if y == 0 {
		c.near[1].drawn |= bit
	} else if y == chunkMask {
		c.near[7].drawn |= bit
	}
}

// wake has a voxel of this chunk and its 26 neighbours looked at in the
// next step.
func (c *Chunk) wake(x, y, z int) {
	sx, sy, sz := x&secMask, y&secMask, z&secMask
	if uint(sx-1) < secSize-2 && uint(sy-1) < secSize-2 && uint(sz-1) < secSize-2 {
		c.busy = true
		c.next[x>>secBits+secs*(y>>secBits+secs*(z>>secBits))].grow(int8(sx-1), int8(sy-1), int8(sz-1), int8(sx+1), int8(sy+1), int8(sz+1))
		return
	}
	c.wakeBox(x-1, y-1, z-1, x+1, y+1, z+1)
}

func (c *Chunk) wakeBox(x0, y0, z0, x1, y1, z1 int) {
	z0, z1 = max(z0, 0), min(z1, Height-1)
	for gz := z0 >> secBits; gz <= z1>>secBits; gz++ {
		for gy := y0 >> secBits; gy <= y1>>secBits; gy++ {
			for gx := x0 >> secBits; gx <= x1>>secBits; gx++ {
				n := c.near[(gy>>(ChunkBits-secBits)+1)*3+gx>>(ChunkBits-secBits)+1]
				bx, by, bz := gx<<secBits, gy<<secBits, gz<<secBits
				n.busy = true
				n.next[gx&(secs-1)+secs*(gy&(secs-1)+secs*gz)].grow(
					int8(max(x0-bx, 0)), int8(max(y0-by, 0)), int8(max(z0-bz, 0)),
					int8(min(x1-bx, secMask)), int8(min(y1-by, secMask)), int8(min(z1-bz, secMask)))
			}
		}
	}
}

// wakeSide wakes the side, or the edge, of a chunk towards (dx, dy).
func (c *Chunk) wakeSide(dx, dy int) {
	span := func(d int) (int, int) {
		switch d {
		case -1:
			return 0, 0
		case 1:
			return chunkMask, chunkMask
		}
		return 0, chunkMask
	}
	x0, x1 := span(dx)
	y0, y1 := span(dy)
	c.wakeBox(x0, y0, 0, x1, y1, Height-1)
}

// WakeAll has everything looked at in the next step.
func (w *World) WakeAll() {
	for _, c := range w.order {
		c.wakeBox(0, 0, 0, chunkMask, chunkMask, Height-1)
	}
}

// Asleep reports whether nothing is left to happen but slow reactions.
// Chunks at the rim, which can't be stepped, don't count.
func (w *World) Asleep() bool {
	for _, c := range w.order {
		if c.whole && (c.busy || len(c.looks) > 0) {
			return false
		}
	}
	return len(w.debris) == 0 && len(w.bodies) == 0 && len(w.blasts) == 0 && len(w.fronts) == 0
}

// TakeDrawn gives the layers, one bit each, that look different since it
// was last asked.
func (c *Chunk) TakeDrawn() uint64 {
	d := c.drawn
	c.drawn = 0
	return d
}

// Whole reports whether a chunk has all its neighbours, and so is alive.
func (c *Chunk) Whole() bool { return c.whole }

// Events gives what happened since it was last asked.
func (w *World) Events(into []Event) []Event {
	into = append(into, w.events...)
	w.events = w.events[:0]
	return into
}

const maxEvents = 256

func (w *World) event(e Event) {
	if len(w.events) < maxEvents {
		w.events = append(w.events, e)
	}
}

// Hash is a number for the whole state, to compare worlds by.
func (w *World) Hash() uint64 {
	h := uint64(14695981039346656037)
	for _, c := range w.order {
		h = (h ^ uint64(uint32(c.X))<<32 ^ uint64(uint32(c.Y))) * 1099511628211
		for _, v := range c.cells {
			h = (h ^ uint64(v&^stampMask)) * 1099511628211
		}
	}
	for _, d := range w.debris {
		h = (h ^ uint64(d.X) ^ uint64(d.Z)<<32) * 1099511628211
	}
	for _, b := range w.bodies {
		for k := range 3 {
			h = (h ^ uint64(b.pos[k])) * 1099511628211
			h = (h ^ uint64(b.turn[k][0]) ^ uint64(b.turn[k][1])<<32) * 1099511628211
		}
	}
	return h
}

// MatHash is Hash without what only the simulation needs to know: it is the
// same for a copy of the world kept up by Changes.
func (w *World) MatHash() uint64 {
	h := uint64(14695981039346656037)
	for _, c := range w.order {
		h = (h ^ uint64(uint32(c.X))<<32 ^ uint64(uint32(c.Y))) * 1099511628211
		for _, v := range c.cells {
			h = (h ^ uint64(v.Mat())) * 1099511628211
		}
	}
	return h
}

// Count is how many voxels of a material are loaded, debris and rigid pieces included.
func (w *World) Count(m Mat) int {
	n := 0
	for _, c := range w.order {
		for _, v := range c.cells[:ChunkVoxels] {
			if v.Mat() == m {
				n++
			}
		}
	}
	for _, d := range w.debris {
		if d.Cell.Mat() == m {
			n++
		}
	}
	for _, b := range w.bodies {
		for i := range b.parts {
			if b.parts[i].cell.Mat() == m {
				n++
			}
		}
	}
	return n
}

// Around is a chunk's neighbour in one of the eight directions, or nil.
func (c *Chunk) Around(dx, dy int) *Chunk {
	n := c.near[(dy+1)*3+dx+1]
	if n.cells[0].Mat() == Unloaded {
		return nil
	}
	return n
}
