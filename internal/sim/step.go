package sim

// MaxFlow is how far a liquid can look for a way down. It keeps what a step
// touches within the neighbouring chunks.
const MaxFlow = 12

// The six neighbours, and the eight ways sideways.
var six = [6][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}}
var eight = [8][2]int{{1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}, {0, -1}, {1, -1}}

// Step moves the world on by one tick.
func (w *World) Step() {
	w.Tick++
	w.stamp = Cell(w.Tick%255+1) << stampShift
	w.Stepped, w.Awake = 0, 0
	for _, c := range w.order {
		if c.whole && c.busy { // the others keep their place until they can go on
			c.next, c.cur = c.cur, c.next
			for i := range c.next {
				c.next[i] = noBox
			}
			c.busy = false
		} else {
			for i := range c.cur {
				c.cur[i] = noBox
			}
		}
	}
	w.chance(0, 0, 1)
	w.stepBlasts()
	w.stepDebris()
	w.stepBodies()

	// Sideways the order turns around every step, or things would drift.
	fx, fy := w.Tick&1 != 0, w.Tick&2 != 0
	for k := range w.order {
		if fy {
			k = len(w.order) - 1 - k
		}
		if c := w.order[k]; c.whole {
			w.chance(c.X, c.Y, 2)
			w.stepLooks(c)
			w.stepChunk(c, fx, fy)
		}
	}
}

func (w *World) stepChunk(c *Chunk, fx, fy bool) {
	// From the bottom up, so that what falls makes room for what is above.
	for sz := range secsHigh {
		for j := range secs {
			if fy {
				j = secs - 1 - j
			}
			for k := range secs {
				if fx {
					k = secs - 1 - k
				}
				if b := &c.cur[k+secs*(j+secs*sz)]; b.x1 >= 0 {
					w.stepSection(c, k<<secBits, j<<secBits, sz<<secBits, b, fx, fy)
				}
			}
		}
	}
	for range w.RandomTicks {
		r := w.Rand()
		i := int(r%(ChunkVoxels-zStep)) + zStep
		if v := c.cells[i]; w.Rules.Materials[v.Mat()].slow {
			w.react(c, i&chunkMask, i>>ChunkBits&chunkMask, i>>(2*ChunkBits), v, w.Rules.slowTable, false)
		}
	}
}

func (w *World) stepSection(c *Chunk, bx, by, bz int, b *box, fx, fy bool) {
	w.Awake++
	nx, ny := int(b.x1-b.x0)+1, int(b.y1-b.y0)+1
	w.Stepped += nx * ny * (int(b.z1-b.z0) + 1)
	x0, dx, y0, dy := bx+int(b.x0), 1, by+int(b.y0), 1
	if fx {
		x0, dx = bx+int(b.x1), -1
	}
	if fy {
		y0, dy = by+int(b.y1), -1
	}
	mats := w.Rules.Materials
	for z := max(1, bz+int(b.z0)); z <= bz+int(b.z1); z++ {
		for y, j := y0, 0; j < ny; y, j = y+dy, j+1 {
			i := x0 | y<<ChunkBits | z<<(2*ChunkBits)
			for x, k := x0, 0; k < nx; x, k, i = x+dx, k+1, i+dx {
				v := c.cells[i]
				if v&0xff == 0 {
					continue
				}
				if v&stampMask == w.stamp {
					c.wake(x, y, z) // it had its turn; look again next step
					continue
				}
				m := &mats[v.Mat()]
				if m.reacts && w.react(c, x, y, z, v, w.Rules.table, true) {
					continue
				}
				if m.timed && w.time(c, x, y, z, v, m) {
					continue
				}
				switch m.Kind {
				case Solid:
					w.solid(c, x, y, z, i, v, m)
				case Powder:
					w.powder(c, x, y, z, i, v, m)
				case Liquid:
					w.liquid(c, x, y, z, i, v, m)
				case Gas:
					w.gas(c, x, y, z, v, m)
				}
			}
		}
	}
}

// react tries a voxel's reactions with its neighbours, and reports whether
// it turned into something else.
func (w *World) react(c *Chunk, x, y, z int, v Cell, table []uint16, stay bool) bool {
	row := table[int(v.Mat())*MaxMaterials:][:MaxMaterials]
	first := w.RandN(6)
	awake := false
	for k := range 6 {
		n := first + k
		if n >= 6 {
			n -= 6
		}
		o := &six[n]
		nx, ny, nz := x+o[0], y+o[1], z+o[2]
		nv := c.cell(nx, ny, nz)
		r := row[nv.Mat()%MaxMaterials]
		if r == 0 || nz == 0 || nz == Height {
			continue
		}
		q := &w.Rules.reactions[r]
		if q.Exposed && c.cell(nx, ny, nz+1).Mat() != Air {
			continue
		}
		if stay && !awake {
			awake = true
			c.wake(x, y, z)
		}
		if !w.roll(q.Chance) {
			continue
		}
		if q.Blast > 0 {
			w.blasts = append(w.blasts, pending{c.X<<ChunkBits + x, c.Y<<ChunkBits + y, z, int(q.Blast)})
		}
		if q.B != nv.Mat() {
			c.put(nx, ny, nz, w.fresh(q.B))
		}
		if q.A != v.Mat() {
			c.put(x, y, z, w.fresh(q.A))
			w.event(Event{Kind: EvReact, Mat: q.A, X: c.X<<ChunkBits + x, Y: c.Y<<ChunkBits + y, Z: z})
			return true
		}
		return false
	}
	return false
}

// time lets a voxel decay or give something off. It reports whether it
// decayed.
func (w *World) time(c *Chunk, x, y, z int, v Cell, m *Material) bool {
	c.wake(x, y, z)
	if m.Decay > 0 && w.roll(m.Decay) {
		into := m.Into
		if m.Into2P > 0 && w.roll(m.Into2P) {
			into = m.Into2
		}
		c.put(x, y, z, w.fresh(into))
		return true
	}
	if m.EmitP > 0 && w.roll(m.EmitP) {
		o := &six[w.RandN(6)]
		if c.cell(x+o[0], y+o[1], z+o[2]).Mat() == Air {
			c.put(x+o[0], y+o[1], z+o[2], w.fresh(m.Emit))
		}
	}
	return false
}

// solid works out how well a voxel is held up. Resting on something passes
// that support on whole; clinging to a neighbour costs some for each voxel,
// so a ledge can only be Reach long. Cut off from the ground, what is left
// runs down to nothing within a few steps and the piece crumbles, or falls as
// one if its material has a grip.
func (w *World) solid(c *Chunk, x, y, z, i int, v Cell, m *Material) {
	if m.Reach == 255 {
		return
	}
	s := 0
	mats := w.Rules.Materials
	below := c.cells[i-zStep]
	switch mats[below.Mat()].Kind {
	case Solid:
		s = int(below.Aux())
	case Powder:
		s = 255
	}
	if s < 255 {
		hang := int(m.hang)
		if n := c.cells[i+zStep]; mats[n.Mat()].Kind == Solid {
			s = max(s, int(n.Aux())-hang)
		}
		for k := range 4 {
			o := &six[k]
			if n := c.cell(x+o[0], y+o[1], z); mats[n.Mat()].Kind == Solid {
				s = max(s, int(n.Aux())-hang)
			}
		}
	}
	if s <= 0 {
		if m.Grip >= fullGrip && c.asked != w.Tick {
			c.asked = w.Tick // once a step will do
			if w.cutOff(c, x, y, z) {
				return
			}
		}
		c.put(x, y, z, Cell(m.Breaks)|w.stamp|v&tintMask)
		w.event(Event{Kind: EvCrumble, Mat: v.Mat(), X: c.X<<ChunkBits + x, Y: c.Y<<ChunkBits + y, Z: z})
		return
	}
	if uint8(s) != v.Aux() {
		// It lost what was under it. Land that is as it was made stands.
		if m.Grip >= fullGrip && s < int(v.Aux()) && c.edited && mats[below.Mat()].Kind != Solid {
			w.doubt(c, x, y, z)
		}
		c.cells[i] = v.withAux(uint8(s))
		c.wake(x, y, z)
	}
}

// yields reports whether a falling or spreading voxel of density d can push
// into another.
func (w *World) yields(v Cell, d uint8) bool {
	if v.Mat() == Air {
		return true
	}
	m := &w.Rules.Materials[v.Mat()]
	switch m.Kind {
	case Gas:
		return true
	case Liquid:
		return m.Density < d
	}
	return false
}

// move swaps a voxel with the one at another place.
func (w *World) move(c *Chunk, x, y, z int, v Cell, nx, ny, nz int) {
	o := c.cell(nx, ny, nz)
	if o != 0 {
		o = o&^stampMask | w.stamp
	}
	c.put(x, y, z, o)
	c.put(nx, ny, nz, v&^stampMask|w.stamp)
}

// fall drops a voxel as far as it may in one step.
func (w *World) fall(c *Chunk, x, y, z, i int, v Cell, m *Material) bool {
	if !w.yields(c.cells[i-zStep], m.Density) {
		return false
	}
	nz := z - 1
	for n := uint8(1); n < m.Fall && c.cells[i-(z-nz)*zStep] == 0 && c.cells[i-(z-nz+1)*zStep] == 0; n++ {
		nz-- // bedrock is never 0, so this ends
	}
	w.move(c, x, y, z, v, x, y, nz)
	return true
}

func (w *World) powder(c *Chunk, x, y, z, i int, v Cell, m *Material) {
	if w.fall(c, x, y, z, i, v, m) || m.Slide == 0 {
		return
	}
	first := w.Rand() & 7
	for k := range uint32(8) {
		o := &eight[(first+k)&7]
		nx, ny := x+o[0], y+o[1]
		if !w.yields(c.cell(nx, ny, z), m.Density) || !w.yields(c.cell(nx, ny, z-1), m.Density) {
			continue
		}
		if !w.roll(m.Slide) {
			c.wake(x, y, z)
			return
		}
		w.move(c, x, y, z, v, nx, ny, z-1)
		return
	}
}

func (w *World) liquid(c *Chunk, x, y, z, i int, v Cell, m *Material) {
	if m.Move < Always && !w.roll(m.Move) {
		// Thick: it waits, but only if there is somewhere to go.
		if w.yields(c.cells[i-zStep], m.Density) || w.anySide(c, x, y, z, m.Density) {
			c.wake(x, y, z)
		}
		return
	}
	if w.fall(c, x, y, z, i, v.withAux(m.Wander<<2|v.Aux()&3), m) {
		return
	}
	// Look along each of the four ways for a place to go down.
	head := int(v.Aux() & 3)
	turn := 1
	if w.Rand()&1 != 0 {
		turn = 3
	}
	side := -1 // a way that is open, if none leads down
	for k := range 4 {
		d := head
		switch k {
		case 1:
			d += turn
		case 2:
			d += 4 - turn
		case 3:
			d += 2
		}
		d &= 3
		o := &eight[d*2]
		nx, ny := x, y
		for range m.Flow {
			nx, ny = nx+o[0], ny+o[1]
			if !w.yields(c.cell(nx, ny, z), m.Density) {
				break
			}
			if side < 0 {
				side = d
			}
			if w.yields(c.cell(nx, ny, z-1), m.Density) {
				w.move(c, x, y, z, v.withAux(m.Wander<<2|uint8(d)), nx, ny, z)
				return
			}
		}
	}
	if side < 0 {
		return
	}
	left := v.Aux() >> 2
	if w.Rules.Materials[c.cells[i+zStep].Mat()].Kind == Liquid {
		left = max(1, m.Wander) // pressed from above
	}
	if left == 0 {
		return
	}
	o := &eight[side*2]
	w.move(c, x, y, z, v.withAux((left-1)<<2|uint8(side)), x+o[0], y+o[1], z)
}

func (w *World) anySide(c *Chunk, x, y, z int, d uint8) bool {
	return w.yields(c.cell(x+1, y, z), d) || w.yields(c.cell(x-1, y, z), d) || w.yields(c.cell(x, y+1, z), d) || w.yields(c.cell(x, y-1, z), d)
}

func (w *World) gas(c *Chunk, x, y, z int, v Cell, m *Material) {
	c.wake(x, y, z)
	if !w.roll(m.Move) {
		return
	}
	r := w.Rand()
	dx, dy, dz := 0, 0, 1
	if r&3 == 0 { // now and then sideways, or it would rise as a rod
		dz = 0
	}
	for range 3 {
		if dx|dy|dz != 0 {
			n := c.cell(x+dx, y+dy, z+dz)
			k := &w.Rules.Materials[n.Mat()]
			if k.Kind == Void {
				c.put(x, y, z, 0)
				return
			}
			if n.Mat() == Air || k.Kind == Liquid && dz > 0 || k.Kind == Gas && k.Density > m.Density {
				w.move(c, x, y, z, v, x+dx, y+dy, z+dz)
				return
			}
		}
		r >>= 3
		o := &eight[r&7]
		dx, dy = o[0], o[1]
		if dz == 1 {
			dz = int(r >> 3 & 1)
		}
	}
}
