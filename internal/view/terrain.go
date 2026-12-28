package view

import (
	"fmt"
	"image"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kettek/ebistack"

	"cinderbox/internal/sim"
)

// Terrain is drawn as one great sprite stack: every layer of the world is a
// slice, and ebistack draws it. What a stack usually has painted, this one
// has painted anew whenever voxels change.
//
// Chunks are cut into sections of 16 layers. A section that shows gets a slot
// in one big texture, with two slices for each layer: the voxels' sides, and
// half a voxel higher their tops. A section is an ebistack.Sheet whose frames
// are its layers, so that drawing can go through the world layer by layer and
// put players and debris in between.
const (
	secLayers = 16
	secCount  = sim.Height / secLayers
	tile      = sim.ChunkSize
	slotW     = 8 * tile // four layers across, each two slices
	slotH     = 4 * tile
	atlasW    = 4096
	atlasH    = 2048
	slotsX    = atlasW / slotW
	slots     = slotsX * (atlasH / slotH)
)

// maxSlices is the most slices drawn for one layer of voxels. The lower the
// camera, the taller walls are on the screen and the more it takes to fill
// them: the sides' slice then comes twice.
const maxSlices = 3

// slot is a section's place in the texture, and the stacks that draw it.
type slot struct {
	sheet  ebistack.Sheet
	sprite [maxSlices + 1]ebistack.Sprite // by slices drawn for each layer
	img    *ebiten.Image
	pix    []byte
	dirty  uint16 // layers painted and not yet uploaded
}

// patch is how a chunk looks.
type patch struct {
	c      *sim.Chunk
	slots  [secCount]*slot
	stale  uint64 // layers to paint
	shown  uint64 // layers with something to see
	tops   [tile * tile]int8
	shade  [tile * tile]int8 // up to this height the sun doesn't reach
	low    int               // nothing below this can be seen
	high   int
	cut    int
	glows  []glow
	fresh  bool // tops and shade have never been worked out
	reckon bool // they may have changed
	seen   int
}

type glow struct {
	x, y, z float64
	r, g, b float32
	n       float32
}

type terrain struct {
	w       *sim.World
	atlas   *ebiten.Image
	free    []*slot
	patches map[sim.At]*patch
	tick    int
	cut     int // layers from here on aren't shown

	opaque [sim.MaxMaterials]bool
	mats   [sim.MaxMaterials]look

	above, here, spare *[side * side]bool
	Painted            int // layers painted in the last frame, for whoever measures
}

type look struct {
	col   [16][3]int32
	alpha int32 // of one slice; 256 is solid
	deep  int32 // of one slice under the surface
	glow  int32
	thin  bool // liquid or glass: seen through
	gas   bool
}

// side is a chunk's width with one voxel of its neighbours on either side.
const side = tile + 2

func newTerrain(w *sim.World) *terrain {
	t := &terrain{w: w, atlas: ebiten.NewImage(atlasW, atlasH), patches: map[sim.At]*patch{}, cut: sim.Height,
		above: new([side * side]bool), here: new([side * side]bool)}
	for i := range slots {
		at := image.Pt(i%slotsX*slotW, i/slotsX*slotH)
		s := &slot{img: t.atlas.SubImage(image.Rectangle{Min: at, Max: at.Add(image.Pt(slotW, slotH))}).(*ebiten.Image), pix: make([]byte, 4*slotW*slotH)}
		s.sheet = ebistack.Sheet{FrameWidth: tile, FrameHeight: tile, Stacks: []ebistack.Stack{{Name: "land"}}}
		for n := 2; n <= maxSlices; n++ {
			a := ebistack.Animation{Name: fmt.Sprint(n)}
			for l := range secLayers {
				part := func(k int) ebistack.Slice {
					p := at.Add(image.Pt((l%4*2+k)*tile, l/4*tile))
					return ebistack.Slice{Shading: 1, Image: t.atlas.SubImage(image.Rectangle{Min: p, Max: p.Add(image.Pt(tile, tile))}).(*ebiten.Image)}
				}
				var f ebistack.Frame
				for range n - 1 {
					f.Slices = append(f.Slices, part(0))
				}
				f.Slices = append(f.Slices, part(1))
				a.AddFrame(f)
			}
			s.sheet.Stacks[0].AddAnimation(a)
			s.sprite[n] = ebistack.MakeSprite(&s.sheet, "land", a.Name)
		}
		t.free = append(t.free, s)
	}
	for i := range w.Rules.Materials {
		m := &w.Rules.Materials[i]
		l := &t.mats[i]
		l.gas = m.Kind == sim.Gas
		l.thin = m.Alpha < 255
		t.opaque[i] = m.Kind != sim.Empty && !l.gas && !l.thin
		a := float64(m.Alpha) / 255
		l.alpha = int32(256 * (1 - math.Sqrt(1-a))) // two slices make up a voxel
		l.deep = l.alpha / 3
		l.glow = int32(m.Glow)
		for k := range l.col {
			if len(m.Colors) == 0 {
				break
			}
			c := m.Colors[k%len(m.Colors)]
			l.col[k] = [3]int32{int32(c >> 16 & 255), int32(c >> 8 & 255), int32(c & 255)}
		}
	}
	return t
}

// The sun stands low in the direction of (2, 1): a shadow falls so many
// voxels down for each step away from what casts it.
const (
	sunX, sunY = 2, 1
	sunSteps   = 9
	sunDrop    = 2 // for each (2, 1) step
)

// update brings the picture up to the world, painting for as long as limit
// says; what is left waits for the next frame. visible are the chunks on
// screen, the nearest first.
func (t *terrain) update(visible []*sim.Chunk, limit time.Duration) {
	until := time.Now().Add(limit)
	t.tick++
	t.Painted = 0
	for _, c := range visible {
		p := t.patches[c.At]
		if p == nil || p.c != c {
			if p != nil {
				t.drop(p)
			}
			p = &patch{c: c, fresh: true, reckon: true, cut: t.cut}
			t.patches[c.At] = p
		}
		p.seen = t.tick
		if d := c.TakeDrawn(); d != 0 {
			p.stale |= d | d>>1 // the layer below may have come to light
			p.reckon = true
		}
		if p.cut != t.cut {
			p.stale, p.reckon, p.cut = from(0), true, t.cut
		}
	}
	for at, p := range t.patches {
		if t.tick-p.seen > 90 {
			t.drop(p)
			delete(t.patches, at)
		}
	}
	for _, c := range visible {
		p := t.patches[c.At]
		if p.reckon && (p.stale != 0 || p.fresh || t.tick&3 == 0) {
			t.reckon(p)
		}
	}
	for _, c := range visible {
		if t.Painted > 0 && time.Now().After(until) {
			break
		}
		t.paint(t.patches[c.At])
	}
}

// from is the layers from z up, one bit each.
func from(z int) uint64 { return ^uint64(0) << z }

func (t *terrain) drop(p *patch) {
	for i, s := range p.slots {
		if s != nil {
			t.free = append(t.free, s)
			p.slots[i] = nil
		}
	}
}

// at is a voxel up to a chunk's width around a chunk, air where nothing is
// loaded.
func voxel(c *sim.Chunk, x, y, z int) sim.Mat {
	if uint(x|y) >= tile {
		n := c.Around(x>>sim.ChunkBits, y>>sim.ChunkBits)
		if n == nil {
			return sim.Air
		}
		c, x, y = n, x&(tile-1), y&(tile-1)
	}
	return c.Row(y, z)[x].Mat()
}

// reckon works out where the ground is seen from above and where shadows
// fall, and what has to be painted again for it.
func (t *terrain) reckon(p *patch) {
	p.reckon = false
	low, high := sim.Height, 0
	changed := p.fresh
	for y := range tile {
		for x := range tile {
			z := t.cut - 1
			water := 0
			top := 0
			for ; z > 0; z-- {
				m := p.c.Row(y, z)[x].Mat()
				if m == sim.Air {
					continue
				}
				top = max(top, z)
				if t.opaque[m] {
					break
				}
				if t.mats[m].thin && !t.mats[m].gas {
					if water++; water > 5 { // deep enough to see no further
						break
					}
				}
			}
			if i := y*tile + x; p.tops[i] != int8(z) {
				p.tops[i] = int8(z)
				changed = true
			}
			low, high = min(low, z), max(high, top)
		}
	}
	// A look into a cave from its mouth goes a little further down.
	low = max(1, low-4)
	if low < p.low || p.fresh {
		p.stale |= from(low)
	}
	p.low, p.high = low, high
	if changed {
		// Shadows here may differ, and those cast on the neighbours.
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if q := t.patches[sim.At{X: p.c.X + dx, Y: p.c.Y + dy}]; q != nil && q != p && !q.fresh {
					t.cast(q)
				}
			}
		}
		p.fresh = false
		t.cast(p)
	}
}

// cast works out a chunk's shadows from the heights around it.
func (t *terrain) cast(p *patch) {
	var around [9]*patch
	for i := range around {
		around[i] = t.patches[sim.At{X: p.c.X + i%3 - 1, Y: p.c.Y + i/3 - 1}]
	}
	for y := range tile {
		for x := range tile {
			h := 0
			for k := 1; k <= sunSteps; k++ {
				x, y := x-k*sunX, y-k*sunY
				q := around[(y>>sim.ChunkBits+1)*3+x>>sim.ChunkBits+1]
				if q == nil || q.fresh {
					break
				}
				h = max(h, int(q.tops[y&(tile-1)*tile+x&(tile-1)])-k*sunDrop)
			}
			i := y*tile + x
			if was := int(p.shade[i]); was != h {
				p.shade[i] = int8(h)
				a, b := min(was, h), max(was, h)
				p.stale |= from(a) &^ from(b+1)
			}
		}
	}
}

func (t *terrain) solidAt(c *sim.Chunk, z int, out *[side * side]bool) {
	if z >= t.cut || z >= sim.Height {
		clear(out[:])
		return
	}
	for y := range tile {
		row := c.Row(y, z)
		o := out[(y+1)*side+1:][:tile]
		for x, v := range row {
			o[x] = t.opaque[v.Mat()%sim.MaxMaterials]
		}
		out[(y+1)*side] = t.opaque[voxel(c, -1, y, z)]
		out[(y+1)*side+tile+1] = t.opaque[voxel(c, tile, y, z)]
		out[y+1] = t.opaque[voxel(c, y, -1, z)]
		out[(tile+1)*side+y+1] = t.opaque[voxel(c, y, tile, z)]
	}
}

func (t *terrain) paint(p *patch) {
	want := p.stale
	if p.low > 0 {
		want &= from(p.low)
	}
	if want == 0 {
		return
	}
	last := -9
	lit := false
	for z := sim.Height - 1; z >= p.low; z-- {
		bit := uint64(1) << z
		if want&bit == 0 {
			continue
		}
		p.stale &^= bit
		s := p.slots[z/secLayers]
		if z > p.high || z >= t.cut {
			if p.shown&bit != 0 {
				p.shown &^= bit
			}
			continue
		}
		if last == z+1 {
			t.above, t.here = t.here, t.above
		} else {
			t.solidAt(p.c, z+1, t.above)
		}
		t.solidAt(p.c, z, t.here)
		last = z
		if s == nil {
			if len(t.free) == 0 {
				continue
			}
			s = t.free[len(t.free)-1]
			t.free = t.free[:len(t.free)-1]
			clear(s.pix)
			s.dirty = 0xffff
			p.slots[z/secLayers] = s
		}
		if t.layer(p, s, z) {
			p.shown |= bit
		} else {
			p.shown &^= bit
		}
		s.dirty |= 1 << (z % secLayers)
		t.Painted++
		lit = true
	}
	if lit {
		t.glows(p)
	}
	for i, s := range p.slots {
		if s == nil {
			continue
		}
		if p.shown>>(i*secLayers)&0xffff == 0 {
			t.free = append(t.free, s) // nothing left to see of it
			p.slots[i] = nil
			p.stale &^= 0xffff << (i * secLayers)
			continue
		}
		s.upload()
	}
}

func (s *slot) upload() {
	if s.dirty == 0 {
		return
	}
	n := 0
	for d := s.dirty; d != 0; d &= d - 1 {
		n++
	}
	if n > 5 {
		s.img.WritePixels(s.pix)
		s.dirty = 0
		return
	}
	var buf [4 * 2 * tile * tile]byte
	for l := range secLayers {
		if s.dirty>>l&1 == 0 {
			continue
		}
		x, y := l%4*2*tile, l/4*tile
		for r := range tile {
			copy(buf[r*8*tile:][:8*tile], s.pix[4*((y+r)*slotW+x):])
		}
		at := s.img.Bounds().Min.Add(image.Pt(x, y))
		s.img.SubImage(image.Rectangle{Min: at, Max: at.Add(image.Pt(2*tile, tile))}).(*ebiten.Image).WritePixels(buf[:])
	}
	s.dirty = 0
}

// layer paints both slices of one layer and reports whether there is
// anything to see in it.
func (t *terrain) layer(p *patch, s *slot, z int) bool {
	l := z % secLayers
	at := 4 * (l/4*tile*slotW + l%4*2*tile)
	any := false
	up := 236 + int32(z)*40/sim.Height // higher is a little lighter
	for y := range tile {
		row := p.c.Row(y, z)
		var over []sim.Cell
		if z+1 < t.cut && z+1 < sim.Height {
			over = p.c.Row(y, z+1)
		}
		out := s.pix[at+4*y*slotW:][:8*tile]
		for x, v := range row {
			a, b := out[4*x:][:4], out[4*(tile+x):][:4]
			m := v.Mat()
			if m == sim.Air {
				a[0], a[1], a[2], a[3], b[0], b[1], b[2], b[3] = 0, 0, 0, 0, 0, 0, 0, 0
				continue
			}
			k := &t.mats[m%sim.MaxMaterials]
			i := (y+1)*side + x + 1
			covered := t.above[i]
			e, w, n, o := t.here[i+1], t.here[i-1], t.here[i+side], t.here[i-side]
			if covered {
				// The half of a voxel above a step shows what is under the
				// step's own voxel.
				e, w, n, o = e && t.above[i+1], w && t.above[i-1], n && t.above[i+side], o && t.above[i-side]
			}
			if covered && e && w && n && o {
				a[0], a[1], a[2], a[3], b[0], b[1], b[2], b[3] = 0, 0, 0, 0, 0, 0, 0, 0
				continue
			}
			any = true
			col := &k.col[v.Tint()&15]
			alpha := k.alpha
			if k.thin && !k.gas {
				if over != nil && over[x].Mat() == m {
					alpha = k.deep
				}
			} else if !k.gas {
				alpha = 256
			}

			// The sides: lighter towards the sun, which stands behind
			// (-x, -y).
			sideL := int32(172)
			if !w || !o {
				sideL = 218
			}
			if !e || !n {
				if sideL == 218 {
					sideL = 196
				} else {
					sideL = 154
				}
			}
			topL := int32(256)
			if covered {
				topL = sideL + 10
			} else {
				// Corners between floor and wall are darker.
				for _, j := range [4]int{i + 1, i - 1, i + side, i - side} {
					if t.above[j] {
						topL -= 16
					}
				}
			}
			tint := [3]int32{256, 252, 244}
			if z < int(p.shade[y*tile+x]) {
				tint = [3]int32{150, 160, 186}
			}
			for q := range 3 {
				c := col[q]
				lt := tint[q] * up >> 8
				ls, lp := sideL*lt>>8, topL*lt>>8
				if k.glow > 0 {
					ls, lp = max(ls, k.glow), max(lp, k.glow+20)
				}
				a[q] = byte(min(255, c*ls>>8) * alpha >> 8)
				b[q] = byte(min(255, c*lp>>8) * alpha >> 8)
			}
			a[3] = byte(alpha * 255 >> 8)
			b[3] = a[3]
			if alpha == 256 {
				a[3], b[3] = 255, 255
			}
		}
	}
	return any
}

// glows gathers what shines in a chunk into a few lights.
func (t *terrain) glows(p *patch) {
	const cell = 8
	var sum [tile / cell * tile / cell * sim.Height / cell]glow
	for z := p.low; z <= min(p.high, t.cut-1); z++ {
		for y := range tile {
			for x, v := range p.c.Row(y, z) {
				k := &t.mats[v.Mat()%sim.MaxMaterials]
				if k.glow < 60 || z+1 < sim.Height && t.opaque[voxel(p.c, x, y, z+1)] {
					continue
				}
				g := &sum[x/cell+tile/cell*(y/cell+tile/cell*(z/cell))]
				c := &k.col[0]
				f := float32(k.glow) / 255
				g.x += float64(x)
				g.y += float64(y)
				g.z += float64(z)
				g.r += float32(c[0]) / 255 * f
				g.g += float32(c[1]) / 255 * f
				g.b += float32(c[2]) / 255 * f
				g.n++
			}
		}
	}
	p.glows = p.glows[:0]
	bx, by := float64(p.c.X*tile), float64(p.c.Y*tile)
	for _, g := range sum {
		if g.n > 0 {
			n := float64(g.n)
			p.glows = append(p.glows, glow{bx + g.x/n + 0.5, by + g.y/n + 0.5, g.z / n, g.r / g.n, g.g / g.n, g.b / g.n, g.n})
		}
	}
}

// drawLayer draws one layer of the chunks given.
func (t *terrain) drawLayer(dst *ebiten.Image, cam *camera, ps []*patch, z int) {
	for _, p := range ps {
		if p.shown>>z&1 == 0 || z < p.low {
			continue
		}
		s := p.slots[z/secLayers]
		if s == nil {
			continue
		}
		sp := &s.sprite[cam.slices]
		sp.SetFrame(z % secLayers)
		sp.Rotation, sp.Scale = cam.angle, cam.scale
		sp.SliceDistance = cam.rise / float64(cam.slices)
		var op ebiten.DrawImageOptions
		op.GeoM.Scale(1, cam.squash)
		op.GeoM.Translate(cam.project(float64(p.c.X*tile+tile/2), float64(p.c.Y*tile+tile/2), float64(z)))
		sp.Draw(dst, &op)
	}
}

// opaqueAt reports whether a voxel can't be seen through, as far as it is
// shown.
func (t *terrain) opaqueAt(x, y, z int) bool {
	return z < t.cut && t.opaque[t.w.Get(x, y, z).Mat()%sim.MaxMaterials]
}
