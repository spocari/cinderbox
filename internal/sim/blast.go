package sim

import (
	"cmp"
	"math"
	"slices"
)

// pending is a blast set off by a reaction, for the next step.
type pending struct{ x, y, z, power int }

// blastsPerStep keeps a powder store from going off in one long step.
const blastsPerStep = 6

func (w *World) stepBlasts() {
	n := min(len(w.blasts), blastsPerStep)
	for _, b := range w.blasts[:n] {
		w.Blast(b.x, b.y, b.z, b.power, w.Rules.Blast)
	}
	w.blasts = append(w.blasts[:0], w.blasts[n:]...)
	left := frontWork
	for i := 0; i < len(w.fronts) && left > 0; {
		f := w.fronts[i]
		for range frontSpeed {
			if left -= w.widen(f); f.at >= f.power || left <= 0 {
				break
			}
		}
		if f.at < f.power {
			i++
			continue
		}
		w.room = append(w.room, f.reach)
		w.fronts = append(w.fronts[:i], w.fronts[i+1:]...)
	}
}

// Shape is what a blast does with what it breaks.
type Shape struct {
	Throw  Chance // of a broken voxel to fly off as debris
	Fill   Mat    // what may be left in its place
	FillP  Chance
	Gentle bool   // only push: break nothing solid
	Force  Chance // more strength than its reach calls for, in 256ths; 0: none
	Boil   Chance // of a liquid to be gone instead of thrown
}

// shellCell is a voxel of a blast's ball and the one it is behind.
type shellCell struct {
	x, y, z int16
	from    int32 // index into the energy array
	at      int32
	step    int32 // distance from there, in tenths
}

// shell lists a ball's voxels from the middle outwards.
func (w *World) shell(r int) []shellCell {
	if s, ok := w.shells[r]; ok {
		return s
	}
	n := 2*r + 1
	at := func(x, y, z int) int32 { return int32(x + r + n*(y+r+n*(z+r))) }
	var s []shellCell
	for z := -r; z <= r; z++ {
		for y := -r; y <= r; y++ {
			for x := -r; x <= r; x++ {
				d := math.Sqrt(float64(x*x + y*y + z*z))
				if d > float64(r)+0.3 || d == 0 {
					continue
				}
				// The one before it on the way out: one voxel back along
				// the longest side.
				k := float64(max(max(x, -x), y, -y, z, -z))
				back := func(v int) int { return v - int(math.Round(float64(v)/k)) }
				px, py, pz := back(x), back(y), back(z)
				if k > 1 {
					f := (k - 1) / k
					px, py, pz = int(math.Round(float64(x)*f)), int(math.Round(float64(y)*f)), int(math.Round(float64(z)*f))
				}
				pd := math.Sqrt(float64(px*px + py*py + pz*pz))
				s = append(s, shellCell{int16(x), int16(y), int16(z), at(px, py, pz), at(x, y, z), int32(math.Round((d - pd) * 10))})
			}
		}
	}
	key := func(c shellCell) int { x, y, z := int(c.x), int(c.y), int(c.z); return max(x, -x, y, -y, z, -z) }
	slices.SortStableFunc(s, func(a, b shellCell) int { return cmp.Compare(key(a), key(b)) })
	w.shells[r] = s
	return s
}

// MaxBlast is the greatest power a blast can have. Above QuickBlast it grows
// over several steps, a front running outwards.
const (
	QuickBlast = 28
	MaxBlast   = 72
)

// A front is a great blast on its way: a hollow cube of voxels, cut to a
// ball, that is one wider each time.
type front struct {
	x, y, z, power, at int
	how                Shape
	reach              []int32 // energy left, voxel by voxel
}

const (
	maxFronts  = 6     // under way at once; more fizzle
	frontSpeed = 2     // voxels a step
	frontWork  = 24000 // voxels a step for all of them, about
)

// widen takes a front one voxel further and gives how many it went over.
func (w *World) widen(f *front) int {
	f.at++
	k, n, r2 := f.at, 2*f.power+1, f.power*f.power
	i := func(x, y, z int) int { return x + f.power + n*(y+f.power+n*z) }
	// back is the coordinate one voxel nearer the middle, on a cube of k-1.
	back := func(v int) int {
		if v < 0 {
			return -((-2*v*(k-1) + k) / (2 * k))
		}
		return (2*v*(k-1) + k) / (2 * k)
	}
	did := 0
	for z := max(-k, -f.z); z <= min(k, Height-1-f.z); z++ {
		for y := -k; y <= k; y++ {
			step := 1
			if z != -k && z != k && y != -k && y != k {
				step = 2 * k // only the two ends are on the cube
			}
			for x := -k; x <= k; x += step {
				d2 := x*x + y*y + z*z
				if d2 > r2 {
					continue
				}
				did++
				px, py, pz := back(x), back(y), back(z)
				way := int(math.Round(10 * (math.Sqrt(float64(d2)) - math.Sqrt(float64(px*px+py*py+pz*pz)))))
				e := f.reach[i(px, py, f.z+pz)] - int32(way)
				if e > 0 {
					e = int32(w.blow(f.x+x, f.y+y, f.z+z, x, y, z, f.power, int(e), way, f.how))
				}
				f.reach[i(x, y, f.z+z)] = e
			}
		}
	}
	return did
}

func (w *World) startFront(x, y, z, power int, how Shape) {
	if len(w.fronts) >= maxFronts {
		return
	}
	z = min(max(z, 1), Height-1)
	n := 2*power + 1
	f := &front{x: x, y: y, z: z, power: power, how: how}
	if l := len(w.room); l > 0 {
		f.reach, w.room = w.room[l-1], w.room[:l-1]
	}
	if len(f.reach) < n*n*Height {
		f.reach = make([]int32, n*n*Height)
	}
	clear(f.reach)
	e := how.strength(power)
	f.reach[power+n*(power+n*z)] = int32(e)
	w.blow(x, y, z, 0, 0, 1, power, e, 10, how)
	w.fronts = append(w.fronts, f)
}

// strength is the energy a blast starts with, in tenths.
func (s Shape) strength(power int) int { return power*10 + power*10*int(s.Force)/256 }

// Blast breaks what is around a place. Power is how many voxels it reaches
// through air; each voxel broken costs its hardness, so rock shields what is
// behind it.
func (w *World) Blast(x, y, z, power int, how Shape) {
	power = min(power, MaxBlast)
	if power <= 0 {
		return
	}
	w.event(Event{Kind: EvBlast, Power: power, X: x, Y: y, Z: z})
	if power > QuickBlast {
		w.startFront(x, y, z, power, how)
		return
	}
	n := 2*power + 1
	if len(w.reach) < n*n*n {
		w.reach = make([]int32, n*n*n)
	}
	mid := power + n*(power+n*power)
	w.reach[mid] = int32(how.strength(power))
	w.blow(x, y, z, 0, 0, 1, power, how.strength(power), 10, how)
	for _, s := range w.shell(power) {
		e := w.reach[s.from] - s.step
		if e > 0 {
			e = int32(w.blow(x+int(s.x), y+int(s.y), z+int(s.z), int(s.x), int(s.y), int(s.z), power, int(e), int(s.step), how))
		}
		w.reach[s.at] = e
	}
}

// meanWay is how far a blast comes through a voxel on average, in tenths.
const meanWay = 12

// blow lets a blast with energy e, in tenths, at one voxel. It gives the
// energy left. way is how far it came through this voxel, in tenths: slantwise
// that is more, and costs more, or holes would come out square.
func (w *World) blow(x, y, z, dx, dy, dz, power, e, way int, how Shape) int {
	c := w.find(x, y)
	if c == w.wall || z <= 0 || z >= Height {
		return 0
	}
	lx, ly := x&chunkMask, y&chunkMask
	v := c.cells[Index(x, y, z)]
	m := &w.Rules.Materials[v.Mat()]
	switch m.Kind {
	case Empty, Gas:
		if how.FillP > 0 && w.roll(how.FillP) {
			c.put(lx, ly, z, w.fresh(how.Fill))
		}
		return e
	case Solid:
		cost := int(m.Hardness) * way / meanWay
		if how.Gentle {
			return 0
		}
		if cost > e {
			// Not enough to break it. Some of the face comes loose.
			if m.Hardness < 65535 && w.Rand()&3 == 0 && e*2 > cost {
				c.put(lx, ly, z, Cell(m.Breaks)|w.stamp|v&tintMask)
			}
			return 0
		}
		e -= cost
	default:
		e -= max(2, int(m.Hardness)*way/meanWay)
	}
	// Debris flies outwards, the faster the closer, and always a bit up.
	loose := v
	if m.Kind == Solid {
		loose = Cell(m.Breaks) | v&tintMask
	}
	throw, wet := how.Throw, m.Kind == Liquid
	if wet && how.Boil > 0 && w.roll(how.Boil) {
		wet = false
	}
	if wet {
		throw = Always // water is never lost
	}
	switch {
	case w.roll(throw) && w.launch(x, y, z, dx, dy, dz, power, max(e, 10), loose):
		c.put(lx, ly, z, 0)
	case wet:
	case how.FillP > 0 && w.roll(how.FillP):
		c.put(lx, ly, z, w.fresh(how.Fill))
	default:
		c.put(lx, ly, z, 0)
	}
	return e
}

// Debris is a voxel in flight. Places and speeds are in 1/65536 of a voxel.
type Debris struct {
	X, Y, Z    int64
	vx, vy, vz int64
	Cell       Cell
}

// MaxDebris is how many voxels can fly at once.
const MaxDebris = 8000

const (
	one     = 1 << 16
	gravity = one / 14 // a step, each step
)

func (w *World) launch(x, y, z, dx, dy, dz, power, e int, c Cell) bool {
	if len(w.debris) >= MaxDebris {
		return false
	}
	d := int(math.Sqrt(float64(dx*dx+dy*dy+dz*dz))) + 1
	speed := int(one) * min(e, 280) / 90 // of a voxel a step
	jitter := func() int { return w.RandN(one/2) - one/4 }
	w.debris = append(w.debris, Debris{
		X: int64(x*one + one/2), Y: int64(y*one + one/2), Z: int64(z*one + one/2),
		vx: int64(speed*dx/d + jitter()), vy: int64(speed*dy/d + jitter()),
		vz:   int64(max(speed*dz/d, 0) + one/2 + jitter() + min(power, 28)*one/40),
		Cell: c,
	})
	return true
}

// Throw sends a voxel of a material flying. Speeds are in voxels a step.
func (w *World) Throw(x, y, z, vx, vy, vz float64, m Mat) bool {
	if len(w.debris) >= MaxDebris || !w.In(int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))) {
		return false
	}
	f := func(v float64) int64 { return int64(math.Floor(min(max(v, -8), 8) * one)) }
	at := func(v float64) int64 { return int64(math.Floor(v * one)) }
	w.debris = append(w.debris, Debris{at(x), at(y), at(z), f(vx), f(vy), f(vz), w.fresh(m)})
	return true
}

// Flying is the debris in flight, and the outer voxels of rigid pieces. It is
// good until it is asked for again or the next Step.
func (w *World) Flying() []Debris {
	if len(w.bodies) == 0 {
		return w.debris
	}
	w.flying = append(w.flying[:0], w.debris...)
	for _, b := range w.bodies {
		for i := range b.parts {
			if p := &b.parts[i]; p.skin {
				at := b.pos.add(b.out(p.at))
				w.flying = append(w.flying, Debris{X: at[0], Y: at[1], Z: at[2], Cell: p.cell})
			}
		}
	}
	return w.flying
}

func (w *World) stepDebris() {
	kept := w.debris[:0]
	for _, d := range w.debris {
		if w.fly(&d) {
			kept = append(kept, d)
		}
	}
	w.debris = kept
}

// fly moves one voxel of debris; false once it has landed or is gone.
func (w *World) fly(d *Debris) bool {
	d.vz = max(d.vz-gravity, -4*one)
	n := max(d.vx, -d.vx, d.vy, -d.vy, d.vz, -d.vz)/one + 1
	x, y, z := int(d.X>>16), int(d.Y>>16), int(d.Z>>16)
	for range n {
		d.X += d.vx / n
		d.Y += d.vy / n
		d.Z += d.vz / n
		nx, ny, nz := int(d.X>>16), int(d.Y>>16), int(d.Z>>16)
		if nx == x && ny == y && nz == z {
			continue
		}
		if w.find(nx, ny) == w.wall {
			return false // out of the part of the world that is loaded
		}
		if nz < Height { // above the top it still comes down
			if k := w.Rules.Materials[w.Get(nx, ny, nz).Mat()].Kind; k != Empty && k != Gas {
				return w.land(x, y, z, d)
			}
		}
		x, y, z = nx, ny, nz
	}
	return true
}

// land puts debris down in the last free place it passed, or the first
// above it.
func (w *World) land(x, y, z int, d *Debris) bool {
	c := w.find(x, y)
	for ; z < Height; z++ {
		if k := w.Rules.Materials[w.Get(x, y, z).Mat()].Kind; k == Empty || k == Gas {
			v := d.Cell&^stampMask | w.stamp
			if m := &w.Rules.Materials[v.Mat()]; m.Kind == Liquid {
				v = v.withAux(m.Wander<<2 | uint8(w.Rand()&3))
			}
			c.put(x&chunkMask, y&chunkMask, z, v)
			w.event(Event{Kind: EvLand, Mat: v.Mat(), X: x, Y: y, Z: z})
			return false
		}
	}
	return false
}
