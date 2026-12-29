package sim

import (
	"math"
	"math/bits"
)

// Rigid pieces. A tower or a tree that is cut off, or out of balance on what
// is left under it, is taken out of the automaton as one Body, falls, turns,
// breaks where it strikes, and is written back as voxels once it lies still.
//
// Only materials with a Grip take part. Those of one or more hold a piece
// together; those below (leaves, glass) come along with it and break off
// where they touch something. All other solids are ground.
//
// Whole numbers here too: places and speeds are in 1/65536 of a voxel, turns
// and directions of a body in 1/2^24.

const (
	turnBits = 24
	turnOne  = 1 << turnBits

	fullGrip = 10 // Grip, in tenths, from which a material holds others

	minPiece  = 30   // voxels; less than that crumbles
	minCore   = 8    // of them, that hold it together
	tipFor    = 90   // steps a body that is upright may rock before it is slowed down
	sinkFor   = 6    // steps without getting lower after which it is
	restFor   = 12   // steps a body has hardly moved in when it lies still; half when it is down
	maxPiece  = 6000 // voxels; more than that is a hill
	maxBodies = 64
	maxBreaks = 4   // how often a piece's pieces break again
	maxAge    = 900 // steps after which a body is put down as it is
	crown     = 8   // how far leaves reach from the wood they fall with

	looksPerStep = 2  // pieces looked at for balance, in each chunk
	maxLooks     = 24 // waiting for that, in each chunk
	provenFor    = 30 // steps nothing is doubted where a body came to rest
	lookPause    = 12 // steps a chunk looks at nothing after it looked at a hill

	// Pieces are looked for in a chunk and its neighbours: a box this wide.
	boxWide = 3 * ChunkSize
	boxFlat = boxWide * boxWide
)

type vec [3]int64

func (a vec) add(b vec) vec { return vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a vec) sub(b vec) vec { return vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

// scale is a times k, k in 1/2^s.
func (a vec) scale(k int64, s uint) vec { return vec{a[0] * k >> s, a[1] * k >> s, a[2] * k >> s} }
func (a vec) dot(b vec, s uint) int64   { return (a[0]*b[0] + a[1]*b[1] + a[2]*b[2]) >> s }
func (a vec) cross(b vec, s uint) vec {
	return vec{(a[1]*b[2] - a[2]*b[1]) >> s, (a[2]*b[0] - a[0]*b[2]) >> s, (a[0]*b[1] - a[1]*b[0]) >> s}
}

// long is a vector's length. A square root is exact on every machine.
func (a vec) long() int64 { return int64(math.Sqrt(float64(a.dot(a, 0)))) }

// mulDiv is a*b/c without overflow on the way; b and c are above 0.
func mulDiv(a, b, c int64) int64 {
	neg := a < 0
	if neg {
		a = -a
	}
	hi, lo := bits.Mul64(uint64(a), uint64(b))
	if hi >= uint64(c) {
		return 0 // can't be: see turning
	}
	q, _ := bits.Div64(hi, lo, uint64(c))
	if neg {
		return -int64(q)
	}
	return int64(q)
}

// part is one voxel of a body.
type part struct {
	x, y, z int16 // in the body's own lattice
	skin    bool  // it has a free side
	cell    Cell
	at      vec // from the body's middle
}

// Body is a rigid piece on its way down.
type Body struct {
	parts    []part
	wide     [3]int // of the lattice
	mid      vec    // the middle, in the lattice
	pos, vel vec    // of the middle
	spin     vec    // a step, in 1/2^24
	turn     [3]vec // where the lattice's three axes point
	inert    [3]vec // how easily it turns: inverse inertia of one voxel's share
	far      int64  // of the farthest voxel from the middle
	from     vec    // where it started
	touch    []int32
	age      int
	was      [2]vec // the middle, and one end, when last looked at
	still    bool
	low      int64 // the lowest its middle was, and at what age
	sank     int
	seen     int // the age at which was was
	broke    int // times
}

// Bodies is how many rigid pieces are on their way.
func (w *World) Bodies() int { return len(w.bodies) }

// ---- Finding pieces ----

// doubt has the piece that a voxel is part of looked at for balance, soon.
func (w *World) doubt(c *Chunk, x, y, z int) {
	if len(c.looks) >= maxLooks || w.Tick < c.proven {
		return
	}
	for _, l := range c.looks {
		if dx, dy := int(l[0])-x, int(l[1])-y; int(l[2]) == z && max(dx, -dx)+max(dy, -dy) <= 4 {
			return
		}
	}
	c.looks = append(c.looks, [3]int8{int8(x), int8(y), int8(z)})
}

// stepLooks looks at pieces that lost something under them.
func (w *World) stepLooks(c *Chunk) {
	for range looksPerStep {
		if len(c.looks) == 0 || w.Tick < c.calm {
			return
		}
		l := c.looks[0]
		c.looks = append(c.looks[:0], c.looks[1:]...)
		x, y, z := int(l[0]), int(l[1]), int(l[2])
		if len(w.bodies) >= maxBodies || w.Rules.Materials[c.cell(x, y, z).Mat()].Grip < fullGrip {
			continue
		}
		loose := w.piece(c, x, y, z, z)
		keep := c.looks[:0]
		for _, o := range c.looks { // the same piece needs no second look
			if o[2] != l[2] || w.mark[boxIndex(int(o[0]), int(o[1]), int(o[2]))] == 0 {
				keep = append(keep, o)
			}
		}
		c.looks = keep
		if !loose && len(w.found) > maxPiece/8 {
			c.calm = w.Tick + lookPause
		}
		if loose && !w.stands() {
			w.lift(c)
		}
		w.unmark()
	}
}

// cutOff takes the piece with a voxel out of the world if nothing holds it.
func (w *World) cutOff(c *Chunk, x, y, z int) bool {
	if len(w.bodies) >= maxBodies {
		return false
	}
	ok := w.piece(c, x, y, z, 1) && len(w.feet) == 0
	if ok {
		w.lift(c)
	}
	w.unmark()
	return ok
}

func boxIndex(x, y, z int) int32 {
	return int32(x + ChunkSize + boxWide*(y+ChunkSize) + boxFlat*z)
}

func unbox(i int32) (x, y, z int) {
	n := int(i)
	return n%boxWide - ChunkSize, n/boxWide%boxWide - ChunkSize, n / boxFlat
}

// foot is a voxel a piece stands on.
type foot struct{ x, y, grip int }

// piece finds what is joined to a voxel at the height low or above, and what
// it stands on. It is false if that is part of the ground, too large, too
// small, or reaches further than the neighbouring chunks: what is there
// counts as ground whether it is loaded or not.
func (w *World) piece(c *Chunk, x, y, z, low int) bool {
	if w.mark == nil {
		w.mark = make([]uint8, boxFlat*Height)
	}
	mats := w.Rules.Materials
	w.found, w.feet = w.found[:0], w.feet[:0]
	add := func(x, y, z int) {
		i := boxIndex(x, y, z)
		if w.mark[i] == 0 {
			w.mark[i] = 1
			w.found = append(w.found, i)
		}
	}
	add(x, y, z)
	for k := 0; k < len(w.found); k++ {
		if len(w.found) > maxPiece {
			return false
		}
		x, y, z := unbox(w.found[k])
		if x == -ChunkSize || y == -ChunkSize || x == 2*ChunkSize-1 || y == 2*ChunkSize-1 {
			return false
		}
		for d := range six {
			o := &six[d]
			nx, ny, nz := x+o[0], y+o[1], z+o[2]
			m := &mats[c.cell(nx, ny, nz).Mat()]
			down := o[2] < 0
			switch {
			case m.Kind == Powder && down:
				w.feet = append(w.feet, foot{x, y, 0})
			case m.Kind != Solid:
			case down && z == low:
				if m.Grip == 0 || m.Grip >= fullGrip {
					w.feet = append(w.feet, foot{x, y, int(min(m.Grip, mats[c.cell(x, y, z).Mat()].Grip))})
				}
			case m.Grip == 0:
				return false
			case m.Grip >= fullGrip:
				add(nx, ny, nz)
			}
		}
	}
	if len(w.found) < minCore {
		return false
	}
	// What hangs on it.
	for from, n := 0, 0; n < crown; n++ {
		to := len(w.found)
		for _, i := range w.found[from:to] {
			x, y, z := unbox(i)
			for d := range six {
				o := &six[d]
				nx, ny, nz := x+o[0], y+o[1], z+o[2]
				if nz < low || min(nx, ny) < -ChunkSize || max(nx, ny) >= 2*ChunkSize {
					continue
				}
				if m := &mats[c.cell(nx, ny, nz).Mat()]; m.Kind == Solid && m.Grip > 0 && m.Grip < fullGrip {
					add(nx, ny, nz)
				}
			}
		}
		from = to
	}
	return len(w.found) >= minPiece && len(w.found) <= 2*maxPiece
}

func (w *World) unmark() {
	for _, i := range w.found {
		w.mark[i] = 0
	}
}

// ways are eight directions in 256ths; with their opposites, sixteen.
var ways = [8][2]int{{256, 0}, {237, 98}, {181, 181}, {98, 237}, {0, 256}, {-98, 237}, {-181, 181}, {-237, 98}}

// stands reports whether the piece just found stays up on its feet. It would
// tip over the outermost of them; the others hold it back like nails, each
// with its grip and by its distance from there.
func (w *World) stands() bool {
	if len(w.feet) == 0 {
		return false
	}
	n, sx, sy := len(w.found), 0, 0
	for _, i := range w.found {
		x, y, _ := unbox(i)
		sx, sy = sx+x, sy+y
	}
	for i := range 2 * len(ways) {
		ux, uy := ways[i%len(ways)][0], ways[i%len(ways)][1]
		if i >= len(ways) {
			ux, uy = -ux, -uy
		}
		edge := math.MinInt
		for _, f := range w.feet {
			edge = max(edge, f.x*ux+f.y*uy+128)
		}
		load := (sx*ux + sy*uy - n*edge) * 10
		if load <= 0 {
			continue
		}
		hold := 0
		for _, f := range w.feet {
			hold += f.grip * (edge - f.x*ux - f.y*uy)
		}
		if load > hold {
			return false
		}
	}
	return true
}

// ---- Making and breaking bodies ----

// lift turns the piece just found into a body.
func (w *World) lift(c *Chunk) {
	ps := make([]part, len(w.found))
	for k, i := range w.found {
		x, y, z := unbox(i)
		ps[k] = part{x: int16(x + ChunkSize), y: int16(y + ChunkSize), z: int16(z), cell: c.cell(x, y, z) &^ stampMask}
		c.put(x, y, z, 0)
	}
	b := &Body{turn: [3]vec{{turnOne, 0, 0}, {0, turnOne, 0}, {0, 0, turnOne}}}
	lo := w.shape(b, ps)
	b.pos = b.mid.add(vec{int64(c.X<<ChunkBits-ChunkSize+lo[0]) << 16, int64(c.Y<<ChunkBits-ChunkSize+lo[1]) << 16, int64(lo[2]) << 16})
	b.from = b.pos
	w.bodies = append(w.bodies, b)
}

// shape gives a body its parts and works out its middle, its skin and how it
// turns. The lattice is moved to start at 0; lo is by how much.
func (w *World) shape(b *Body, ps []part) (lo [3]int) {
	lo = [3]int{math.MaxInt16, math.MaxInt16, math.MaxInt16}
	hi := [3]int{}
	for i := range ps {
		p := &ps[i]
		for k, v := range [3]int{int(p.x), int(p.y), int(p.z)} {
			lo[k], hi[k] = min(lo[k], v), max(hi[k], v)
		}
	}
	b.parts, b.touch = ps, b.touch[:0]
	var sum vec
	for i := range ps {
		p := &ps[i]
		p.x, p.y, p.z = p.x-int16(lo[0]), p.y-int16(lo[1]), p.z-int16(lo[2])
		sum = sum.add(vec{int64(p.x)<<16 + one/2, int64(p.y)<<16 + one/2, int64(p.z)<<16 + one/2})
	}
	n := int64(len(ps))
	b.mid = vec{sum[0] / n, sum[1] / n, sum[2] / n}
	for k := range 3 {
		b.wide[k] = hi[k] - lo[k] + 1
	}
	w.plot(b)
	var s [3]vec
	b.far = 0
	for i := range ps {
		p := &ps[i]
		p.at = vec{int64(p.x)<<16 + one/2, int64(p.y)<<16 + one/2, int64(p.z)<<16 + one/2}.sub(b.mid)
		p.skin = false
		for d := range six {
			o := &six[d]
			p.skin = p.skin || w.plotted(b, int(p.x)+o[0], int(p.y)+o[1], int(p.z)+o[2]) < 0
		}
		b.far = max(b.far, p.at.long())
		q := vec{p.at[0] >> 8, p.at[1] >> 8, p.at[2] >> 8}
		all := q.dot(q, 0)
		for r := range 3 {
			for t := range 3 {
				s[r][t] -= q[r] * q[t]
			}
			s[r][r] += all
		}
	}
	w.unplot(b)
	b.inert = turning(s, n)
	return lo
}

// turning inverts a sum of inertia, in 65536ths, over n voxels. A piece is at
// most 96 × 96 × 64 wide, so that the determinant fits.
func turning(s [3]vec, n int64) (inv [3]vec) {
	for r := range 3 {
		for t := range 3 {
			s[r][t] = s[r][t] / n >> 8
		}
		s[r][r] += 256/6 + 1 // a voxel is no point
	}
	c := [3]vec{s[1].cross(s[2], 0), s[2].cross(s[0], 0), s[0].cross(s[1], 0)}
	det := max(1, s[0].dot(c[0], 0))
	for r := range 3 {
		for t := range 3 {
			inv[r][t] = mulDiv(c[r][t], 1<<32, det)
		}
	}
	return inv
}

// plot writes the numbers of a body's parts into a grid, plus one, for
// plotted to read; unplot empties it again.
func (w *World) plot(b *Body) {
	if n := b.wide[0] * b.wide[1] * b.wide[2]; len(w.grid) < n {
		w.grid = make([]int32, n)
	}
	for i := range b.parts {
		p := &b.parts[i]
		w.grid[int(p.x)+b.wide[0]*(int(p.y)+b.wide[1]*int(p.z))] = int32(i) + 1
	}
}

func (w *World) unplot(b *Body) {
	for i := range b.parts {
		p := &b.parts[i]
		w.grid[int(p.x)+b.wide[0]*(int(p.y)+b.wide[1]*int(p.z))] = 0
	}
}

// plotted is the number of the part at a place in the lattice, or -1.
func (w *World) plotted(b *Body, x, y, z int) int {
	if uint(x) >= uint(b.wide[0]) || uint(y) >= uint(b.wide[1]) || uint(z) >= uint(b.wide[2]) {
		return -1
	}
	return int(w.grid[x+b.wide[0]*(y+b.wide[1]*z)]) - 1
}

// out turns a direction of the lattice into one of the world, in turns it back.
func (b *Body) out(v vec) vec {
	return vec{
		(b.turn[0][0]*v[0] + b.turn[1][0]*v[1] + b.turn[2][0]*v[2]) >> turnBits,
		(b.turn[0][1]*v[0] + b.turn[1][1]*v[1] + b.turn[2][1]*v[2]) >> turnBits,
		(b.turn[0][2]*v[0] + b.turn[1][2]*v[1] + b.turn[2][2]*v[2]) >> turnBits,
	}
}
func (b *Body) in(v vec) vec {
	return vec{b.turn[0].dot(v, turnBits), b.turn[1].dot(v, turnBits), b.turn[2].dot(v, turnBits)}
}

// remake gives a body other parts of the same lattice, moving as they did.
func (w *World) remake(b *Body, ps []part) {
	mid := b.mid
	lo := w.shape(b, ps)
	r := b.out(b.mid.add(vec{int64(lo[0]) << 16, int64(lo[1]) << 16, int64(lo[2]) << 16}).sub(mid))
	b.pos = b.pos.add(r)
	b.vel = b.vel.add(b.spin.cross(r, turnBits))
}

// scatter lets parts of a body fly on as debris.
func (w *World) scatter(b *Body, ps []part) {
	for i := range ps {
		r := b.out(ps[i].at)
		at, v := b.pos.add(r), b.vel.add(b.spin.cross(r, turnBits))
		d := Debris{at[0], at[1], at[2], v[0], v[1], v[2], w.broken(ps[i].cell)}
		x, y, z := int(at[0]>>16), int(at[1]>>16), int(at[2]>>16)
		if len(w.debris) < MaxDebris && !w.hard(x, y, z) {
			w.debris = append(w.debris, d)
		} else {
			w.drop(x, y, z, d.Cell)
		}
	}
}

// broken is what a solid voxel leaves.
func (w *World) broken(v Cell) Cell { return Cell(w.Rules.Materials[v.Mat()].Breaks) | v&tintMask }

// snap breaks a body across its longest side, where the blow bends it most
// for what holds it there. hard is how fast it struck, in 65536ths of a voxel
// a step.
func (w *World) snap(b *Body, blow contact, hard int64) []*Body {
	ax := 0
	for k := range 3 {
		if b.wide[k] > b.wide[ax] {
			ax = k
		}
	}
	n := b.wide[ax]
	if n < 9 || len(b.parts) < 2*minPiece {
		return nil
	}
	along := func(p *part) int { return int([3]int16{p.x, p.y, p.z}[ax]) }
	many, grip := make([]int64, n), make([]int64, n)
	for i := range b.parts {
		s := along(&b.parts[i])
		many[s]++
		grip[s] += int64(w.Rules.Materials[b.parts[i].cell.Mat()].Grip)
	}
	hit := int((b.in(blow.r)[ax] + b.mid[ax]) >> 16)
	thick := int64(min(b.wide[(ax+1)%3], b.wide[(ax+2)%3]))
	// A blow along the piece doesn't bend it.
	n1 := b.in(blow.n)
	n1[ax] = 0
	hard = hard * n1.long() >> 16
	cut, worst := 0, int64(0)
	for s := 3; s < n-3; s++ {
		bend := int64(0) // by what is on the side away from the blow
		for u := range n {
			if (s > hit) == (u > s) {
				bend += many[u] * int64(max(u-s, s-u))
			}
		}
		// The blow in times of gravity; grip is in tenths.
		if q := bend * (hard * 14 >> 8) / ((grip[s] + 1) * thick); q > worst {
			cut, worst = s, q
		}
	}
	if worst < snapAt {
		return nil
	}
	// A rough break, not a clean one.
	side := func(p *part) bool {
		q := [3]int{int(p.x), int(p.y), int(p.z)}
		q[ax] = 0
		return along(p)+int(tintAt(q[0], q[1], q[2])>>tintShift)%3-1 > cut
	}
	w.plot(b)
	var out []*Body
	old := b.parts
	done := make([]bool, len(old))
	var next []int32
	for i := range old {
		if done[i] {
			continue
		}
		s := side(&old[i])
		done[i] = true
		next = append(next[:0], int32(i))
		for k := 0; k < len(next); k++ {
			p := &old[next[k]]
			for d := range six {
				o := &six[d]
				j := w.plotted(b, int(p.x)+o[0], int(p.y)+o[1], int(p.z)+o[2])
				if j >= 0 && !done[j] && side(&old[j]) == s {
					done[j] = true
					next = append(next, int32(j))
				}
			}
		}
		ps := make([]part, len(next))
		for k, j := range next {
			ps[k] = old[j]
		}
		nb := *b
		nb.touch, nb.parts = nil, ps
		out = append(out, &nb)
	}
	w.unplot(b)
	if len(out) < 2 {
		return nil
	}
	for _, nb := range out {
		nb.broke++
		nb.still = false
		nb.low, nb.sank = math.MaxInt64, nb.age
		if w.holds(nb.parts) {
			w.remake(nb, nb.parts)
		} else {
			w.scatter(nb, nb.parts)
			nb.parts = nil
		}
	}
	return out
}

// snapAt is how much bending a piece bears. Larger is tougher.
const snapAt = 3 << 8

// holds reports whether parts are enough for a body.
func (w *World) holds(ps []part) bool {
	n := 0
	for i := range ps {
		if w.Rules.Materials[ps[i].cell.Mat()].Grip >= fullGrip {
			n++
		}
	}
	return n >= minCore
}

// ---- Moving ----

func (w *World) hard(x, y, z int) bool {
	k := w.Rules.Materials[w.Get(x, y, z).Mat()].Kind
	return k == Solid || k == Powder
}

func (w *World) stepBodies() {
	if len(w.bodies) == 0 {
		return
	}
	var next []*Body
	for _, b := range w.bodies {
		if !w.around(b) { // at the rim it waits, like everything
			next = append(next, b)
			continue
		}
		hard, blow, shed := w.moveBody(b)
		if hard > one/2 {
			p := b.pos.add(blow.r)
			w.event(Event{Kind: EvCrash, Mat: b.parts[0].cell.Mat(), Power: int(int64(len(b.parts)) * hard >> 16), X: int(p[0] >> 16), Y: int(p[1] >> 16), Z: int(p[2] >> 16)})
		}
		if shed != nil {
			ps := make([]part, 0, len(b.parts))
			lost := make([]part, 0, len(shed))
			for i, k := 0, 0; i < len(b.parts); i++ {
				if k < len(shed) && int(shed[k]) == i {
					k++
					lost = append(lost, b.parts[i])
				} else {
					ps = append(ps, b.parts[i])
				}
			}
			w.scatter(b, lost)
			if !w.holds(ps) {
				w.scatter(b, ps)
				continue
			}
			w.remake(b, ps)
		}
		if hard > one/2 && b.broke < maxBreaks {
			if bs := w.snap(b, blow, hard); bs != nil {
				for _, nb := range bs {
					if nb.parts == nil {
						continue
					}
					if len(next) < 2*maxBodies {
						next = append(next, nb)
					} else {
						w.scatter(nb, nb.parts)
					}
				}
				continue
			}
		}
		if !b.still && b.age < maxAge {
			next = append(next, b)
			continue
		}
		// One that only sat down again would be lifted again and again:
		// what it stood on gives way.
		if b.pos.sub(b.from).long() < 3*one/2 && b.turn[2][2] > turnOne*99/100 && b.broke == 0 {
			for _, i := range b.touch {
				b.parts[i].cell = w.broken(b.parts[i].cell)
			}
		}
		w.sit(b)
		w.bake(b)
		// It lies still, so it stands, even if only leaning on something that
		// the look for balance doesn't see.
		lo, hi := b.chunks()
		for y := lo.Y; y <= hi.Y; y++ {
			for x := lo.X; x <= hi.X; x++ {
				w.chunks[At{x, y}].proven = w.Tick + provenFor
			}
		}
	}
	w.bodies = next
}

// around reports whether all chunks a body is in are alive.
func (w *World) around(b *Body) bool {
	lo, hi := b.chunks()
	for y := lo.Y; y <= hi.Y; y++ {
		for x := lo.X; x <= hi.X; x++ {
			if c := w.chunks[At{x, y}]; c == nil || !c.whole {
				return false
			}
		}
	}
	return true
}

// chunks are the chunks from lo to hi that a body may touch.
func (b *Body) chunks() (lo, hi At) {
	r := b.far + 2*one
	return ChunkOf(int((b.pos[0]-r)>>16), int((b.pos[1]-r)>>16)), ChunkOf(int((b.pos[0]+r)>>16), int((b.pos[1]+r)>>16))
}

// contact is where a body touches something: from its middle, and which way
// is out.
type contact struct{ r, n vec }

// moveBody moves a body by one step. It gives the hardest blow it took and
// where, and the parts that came off, by number.
func (w *World) moveBody(b *Body) (hard int64, blow contact, shed []int32) {
	mats := w.Rules.Materials
	b.age++
	b.vel[2] -= gravity
	if l := b.vel.long(); l > 4*one {
		b.vel = b.vel.scale(4*one<<16/l, 16)
	}
	if l := b.spin.long(); l > turnOne/4 {
		b.spin = b.spin.scale(turnOne/4<<16/l, 16)
	}
	n := min(8, (b.vel.long()+b.spin.long()*(b.far>>8)>>(turnBits-8))*10/(7*one)+1)
	for range n {
		b.pos = b.pos.add(vec{b.vel[0] / n, b.vel[1] / n, b.vel[2] / n})
		s := vec{b.spin[0] / n, b.spin[1] / n, b.spin[2] / n}
		for k := range 3 {
			b.turn[k] = b.turn[k].add(s.cross(b.turn[k], turnBits))
		}
		// Keep the axes at right angles and one long.
		t := &b.turn
		t[0] = t[0].scale(turnOne<<turnBits/t[0].long(), turnBits)
		t[1] = t[1].sub(t[0].scale(t[0].dot(t[1], turnBits), turnBits))
		t[1] = t[1].scale(turnOne<<turnBits/t[1].long(), turnBits)
		t[2] = t[0].cross(t[1], turnBits)

		w.hits, b.touch = w.hits[:0], b.touch[:0]
		var push vec
		for i := range b.parts {
			p := &b.parts[i]
			if !p.skin {
				continue
			}
			r := b.out(p.at)
			x, y, z := int((b.pos[0]+r[0])>>16), int((b.pos[1]+r[1])>>16), int((b.pos[2]+r[2])>>16)
			v := w.Get(x, y, z)
			m := &mats[v.Mat()]
			if m.Kind != Solid && m.Kind != Powder {
				continue
			}
			// Leaves and glass break, on either side, instead of stopping it.
			if fast := b.vel.add(b.spin.cross(r, turnBits)).long() > one*2/5; fast {
				if m.Grip > 0 && m.Grip < fullGrip {
					w.find(x, y).put(x&chunkMask, y&chunkMask, z, w.broken(v)|w.stamp)
					continue
				}
				if g := mats[p.cell.Mat()].Grip; g < fullGrip {
					shed = append(shed, int32(i))
					p.skin = false // once is enough
					continue
				}
			}
			var g vec
			for d := range 27 {
				dx, dy, dz := d%3-1, d/3%3-1, d/9-1
				if !w.hard(x+dx, y+dy, z+dz) {
					g = g.add(vec{int64(dx), int64(dy), int64(dz)})
				}
			}
			if l := g.scale(one, 0).long(); l > 0 {
				g = vec{g[0] << 32 / l, g[1] << 32 / l, g[2] << 32 / l}
			} else {
				g = vec{0, 0, one}
			}
			push = push.add(g)
			w.hits = append(w.hits, contact{r, g})
			b.touch = append(b.touch, int32(i))
		}
		if len(w.hits) == 0 {
			continue
		}
		var q, inv [3]vec
		for k := range 3 {
			for j := range 3 {
				q[k] = q[k].add(b.turn[j].scale(b.inert[k][j], turnBits))
			}
		}
		for r := range 3 {
			for k := range 3 {
				inv[r] = inv[r].add(q[k].scale(b.turn[k][r], turnBits))
			}
		}
		// give is how the spin changes for a push along n at r, and how much
		// the place gives way in all.
		give := func(r, n vec) (vec, int64) {
			c := r.cross(n, 16)
			a := vec{inv[0].dot(c, 16), inv[1].dot(c, 16), inv[2].dot(c, 16)}
			return a, one + max(0, a.cross(r, turnBits).dot(n, 16))
		}
		step := max(1, len(w.hits)/24)
		for range 4 {
			for i := 0; i < len(w.hits); i += step {
				h := &w.hits[i]
				v := b.vel.add(b.spin.cross(h.r, turnBits))
				vn := v.dot(h.n, 16)
				if vn >= 0 {
					continue
				}
				if -vn > hard {
					hard, blow = -vn, *h
				}
				a, k := give(h.r, h.n)
				j := -vn * 11 / 10 << 16 / k
				b.vel = b.vel.add(h.n.scale(j, 16))
				b.spin = b.spin.add(a.scale(j, 16))
				side := v.sub(h.n.scale(vn, 16))
				if l := side.long(); l > 16 {
					side = vec{side[0] << 16 / l, side[1] << 16 / l, side[2] << 16 / l}
					a, k := give(h.r, side)
					j := min(j*6/10, l<<16/k)
					b.vel = b.vel.sub(side.scale(j, 16))
					b.spin = b.spin.sub(a.scale(j, 16))
				}
			}
		}
		if l := push.long(); l > 0 {
			b.pos = b.pos.add(vec{push[0] * (one / 16) / l, push[1] * (one / 16) / l, push[2] * (one / 16) / l})
		}
	}
	b.spin = b.spin.scale(one*199/200, 16)
	// What gets no lower is down: it comes to rest. One that is upright may
	// only be rocking, and go over yet.
	if b.age == 1 || b.pos[2] < b.low-one/8 {
		b.low, b.sank = b.pos[2], b.age
	}
	over := b.turn[2][2] < turnOne*7/10 || b.broke > 0
	over = over || b.age > tipFor
	if len(w.hits) > 0 && over && b.age-b.sank > sinkFor {
		b.vel, b.spin = b.vel.scale(one/2, 16), b.spin.scale(one/2, 16)
	}
	// What starts to tip is slow, too; so not speed counts but the way made.
	wait := restFor
	if over {
		wait /= 2
	}
	if b.age-b.seen >= wait {
		b.seen = b.age
		now := [2]vec{b.pos, b.pos.add(b.out(vec{b.far, b.far, b.far}))}
		b.still = now[0].sub(b.was[0]).long() < one/3 && now[1].sub(b.was[1]).long() < one/2
		b.was = now
	}
	return hard, blow, sorted(shed)
}

// sorted puts numbers found in several rounds in order.
func sorted(a []int32) []int32 {
	for i := 1; i < len(a); i++ {
		for k := i; k > 0 && a[k] < a[k-1]; k-- {
			a[k], a[k-1] = a[k-1], a[k]
		}
	}
	return a
}

// ---- Putting down ----

// undo is a voxel as it was before landed.
type undo struct {
	c      *Chunk
	i      int
	v      Cell
	edited bool
}

// write puts a voxel, or only pretends to while landed runs.
func (w *World) write(c *Chunk, x, y, z int, v Cell) {
	if !w.pretend {
		c.put(x&chunkMask, y&chunkMask, z, v)
		return
	}
	i := Index(x, y, z)
	w.undo = append(w.undo, undo{c, i, c.cells[i], c.edited})
	c.cells[i] = v
	c.edited = true
}

// drop puts a voxel in the first free place from z upwards.
func (w *World) drop(x, y, z int, v Cell) {
	c := w.find(x, y)
	if c == w.wall {
		return
	}
	for z = max(z, 1); z < Height; z++ {
		if k := w.Rules.Materials[c.cells[Index(x, y, z)].Mat()].Kind; k == Empty || k == Gas {
			w.write(c, x, y, z, v&^stampMask|w.stamp)
			return
		}
	}
}

// sit lowers a body that lies still onto what it lies on. Written back with a
// gap under it, it would be cut off, and fall again.
func (w *World) sit(b *Body) {
	const by = one / 4
	for range 8 {
		b.pos[2] -= by
		for i := range b.parts {
			if p := &b.parts[i]; p.skin {
				q := b.pos.add(b.out(p.at))
				if w.hard(int(q[0]>>16), int(q[1]>>16), int(q[2]>>16)) {
					b.pos[2] += by
					return
				}
			}
		}
	}
}

// bake writes a body back as voxels. It asks for each voxel of the world
// which part is there, so that a turned body has no holes; its count may
// change by a few in a hundred.
func (w *World) bake(b *Body) {
	w.plot(b)
	var lo, hi [3]int
	for k := range 3 { // a box around the turned lattice
		a, z := b.pos[k], b.pos[k]
		for j := range 3 {
			u, v := -b.mid[j]>>8*b.turn[j][k]>>16, (int64(b.wide[j])<<16-b.mid[j])>>8*b.turn[j][k]>>16
			a, z = a+min(u, v), z+max(u, v)
		}
		lo[k], hi[k] = int(a>>16)-1, int(z>>16)+1
	}
	type wet struct {
		x, y, z int
		v       Cell
	}
	var spill []wet
	for z := max(lo[2], 1); z <= min(hi[2], Height-1); z++ {
		for y := lo[1]; y <= hi[1]; y++ {
			for x := lo[0]; x <= hi[0]; x++ {
				p := b.in(vec{int64(x)<<16 + one/2, int64(y)<<16 + one/2, int64(z)<<16 + one/2}.sub(b.pos)).add(b.mid)
				i := w.plotted(b, int(p[0]>>16), int(p[1]>>16), int(p[2]>>16))
				if i < 0 {
					continue
				}
				c := w.find(x, y)
				if c == w.wall {
					continue
				}
				v := b.parts[i].cell
				old := c.cells[Index(x, y, z)]
				switch w.Rules.Materials[old.Mat()].Kind {
				case Solid, Powder:
					spill = append(spill, wet{x, y, z, w.broken(v)})
					continue
				case Liquid: // never lost
					spill = append(spill, wet{x, y, z, old})
				}
				if w.Rules.Materials[v.Mat()].Kind == Solid {
					v |= held
				}
				w.write(c, x, y, z, v|w.stamp)
			}
		}
	}
	w.unplot(b)
	for _, s := range spill {
		w.drop(s.x, s.y, s.z, s.v)
	}
}

// Landed runs do on the world as if every body had come down where it is,
// and then lets them go on. It is for keeping a world.
func (w *World) Landed(do func()) {
	w.pretend = true
	for _, b := range w.bodies {
		w.bake(b)
	}
	do()
	for i := len(w.undo) - 1; i >= 0; i-- {
		u := &w.undo[i]
		u.c.cells[u.i], u.c.edited = u.v, u.edited
	}
	clear(w.undo)
	w.undo, w.pretend = w.undo[:0], false
}

// putDown ends the bodies in a chunk that is about to go.
func (w *World) putDown(at At) {
	keep := w.bodies[:0]
	for _, b := range w.bodies {
		lo, hi := b.chunks()
		if at.X >= lo.X && at.X <= hi.X && at.Y >= lo.Y && at.Y <= hi.Y {
			w.bake(b)
		} else {
			keep = append(keep, b)
		}
	}
	clear(w.bodies[len(keep):])
	w.bodies = keep
}
