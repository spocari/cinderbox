package view

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	_ "image/png"
	"math"
	"slices"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/kettek/ebistack"

	"cinderbox/assets"
	"cinderbox/internal/game"
	"cinderbox/internal/sim"
)

//go:embed eyethings.kage
var thingsSource []byte

var thingsShader = sync.OnceValues(func() (*ebiten.Shader, error) { return ebiten.NewShader(thingsSource) })

// sight is where the player looks from and to, for one picture.
type sight struct {
	at               [3]float64
	ahead, right, up [3]float64 // each 1 long
	u, v             float64    // half the view's width and height, 1 ahead
	w, h             float64
	far              float64
}

func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func (p *play) sight(angle, pitch float64) sight {
	at := p.between(p.from, p.to)
	sin, cos := math.Sincos(angle)
	s, k := math.Sincos(pitch)
	v := math.Tan(65 * math.Pi / 360)
	return sight{
		at:    [3]float64{at[0], at[1], p.eye.z},
		ahead: [3]float64{-sin * k, -cos * k, s},
		right: [3]float64{cos, -sin, 0},
		up:    [3]float64{sin * s, cos * s, k},
		u:     v * float64(p.a.w) / float64(p.a.h), v: v,
		w: float64(p.a.w), h: float64(p.a.h),
		far: float64(min(p.a.opt.Radius, eyeReach) * tile),
	}
}

// project gives the place on the screen of a place in the world, and how far
// ahead it is: not above 0 is behind the player.
func (s *sight) project(x, y, z float64) (sx, sy, ahead float64) {
	d := [3]float64{x - s.at[0], y - s.at[1], z - s.at[2]}
	ahead = dot(d, s.ahead)
	k := max(ahead, 1e-6)
	return s.w / 2 * (1 + dot(d, s.right)/(k*s.u)), s.h / 2 * (1 - dot(d, s.up)/(k*s.v)), ahead
}

// frame is the rectangle on the screen that a ball fits in.
func (s *sight) frame(x, y, z, r float64) (x0, y0, x1, y1 float64, ok bool) {
	sx, sy, d := s.project(x, y, z)
	if d < -r {
		return
	}
	if d < r*1.01 {
		return 0, 0, s.w, s.h, true // it is all around
	}
	k := r / (d - r)
	dx := k * (s.w/2/s.u + math.Abs(sx-s.w/2))
	dy := k * (s.h/2/s.v + math.Abs(sy-s.h/2))
	x0, y0, x1, y1 = max(0, sx-dx-1), max(0, sy-dy-1), min(s.w, sx+dx+1), min(s.h, sy+dy+1)
	return x0, y0, x1, y1, x0 < x1 && y0 < y1
}

// gaze finds the voxel in the middle of the view. Gas is seen through, and so
// is water from within. Without one it gives a place in the air.
func (p *play) gaze() (at [3]float64, ok bool) {
	s := p.sight(p.turn, p.eye.pitch)
	w := p.scene.World()
	under := true
	walk(s.at, s.ahead, func(x, y, z int, far float64) bool {
		if far > s.far {
			return true
		}
		k := w.Rules.Materials[w.Get(x, y, z).Mat()].Kind
		under = under && k == sim.Liquid
		if w.In(x, y, z) && k != sim.Empty && k != sim.Gas && !under {
			at, ok = [3]float64{float64(x) + 0.5, float64(y) + 0.5, float64(z) + 0.5}, true
		}
		return ok
	})
	if !ok {
		for i := range at {
			at[i] = s.at[i] + 80*s.ahead[i]
		}
	}
	return at, ok
}

// cube is a voxel that isn't in the land.
type cube struct {
	x, y, z, r float64 // the middle, and half its width
	col        [3]float32
	far        int
}

// bit is a voxel of a model.
type bit struct {
	x, y, z float64
	col     [3]float32
}

// modelBits are the voxels of a frame of a model that can be seen from
// outside, in its own measure, from its foot.
func (e *eye) modelBits(s *ebistack.Sprite) []bit {
	all := s.Slices()
	if len(all) == 0 {
		return nil
	}
	key := all[0].Image.Bounds().Min
	if b, ok := e.bits[key]; ok {
		return b
	}
	full := func(k, x, y int) bool {
		if k < 0 || k >= len(all) {
			return false
		}
		r := all[k].Image.Bounds()
		at := r.Min.Add(image.Pt(x, y))
		if !at.In(r) {
			return false
		}
		_, _, _, a := e.models.At(at.X, at.Y).RGBA()
		return a > 0
	}
	var out []bit
	for k := range all {
		r := all[k].Image.Bounds()
		for y := range r.Dy() {
			for x := range r.Dx() {
				if !full(k, x, y) || full(k-1, x, y) && full(k+1, x, y) && full(k, x-1, y) && full(k, x+1, y) && full(k, x, y-1) && full(k, x, y+1) {
					continue
				}
				cr, cg, cb, _ := e.models.At(r.Min.X+x, r.Min.Y+y).RGBA()
				out = append(out, bit{float64(x) + 0.5 - float64(r.Dx())/2, float64(y) + 0.5 - float64(r.Dy())/2, float64(k) + 0.5,
					[3]float32{float32(cr) / 65535, float32(cg) / 65535, float32(cb) / 65535}})
			}
		}
	}
	e.bits[key] = out
	return out
}

func loadModelPicture() (image.Image, error) {
	b, err := assets.FS.ReadFile("models.png")
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	return img, err
}

// model adds a model's voxels, its foot at a place.
func (e *eye) model(s *ebistack.Sprite, x, y, foot, angle, size float64) {
	sin, cos := math.Sincos(angle)
	step := modelScale * size
	for _, b := range e.modelBits(s) {
		e.cubes = append(e.cubes, cube{x: x + (b.x*cos-b.y*sin)*step, y: y + (b.x*sin+b.y*cos)*step, z: foot + b.z*step, r: step * 0.56, col: b.col})
	}
}

// shotAt is where a shot is between two steps.
func (p *play) shotAt(s *game.Shot) [3]float64 {
	at := [3]float64{s.X, s.Y, s.Z}
	if was, ok := p.was[s.ID]; ok {
		at = p.between(was, at)
	}
	return at
}

// gatherCubes collects all that flies or walks.
func (p *play) gatherCubes() {
	e := p.eye
	e.cubes = e.cubes[:0]
	for _, d := range p.scene.Flying() {
		c := &p.land.mats[d.Cell.Mat()%sim.MaxMaterials].col[d.Cell.Tint()&15]
		e.cubes = append(e.cubes, cube{x: float64(d.X) / 65536, y: float64(d.Y) / 65536, z: float64(d.Z) / 65536, r: 0.5,
			col: [3]float32{float32(c[0]) / 255, float32(c[1]) / 255, float32(c[2]) / 255}})
	}
	ps := p.scene.Players()
	for i := range ps {
		if q := &ps[i]; q.ID != p.me {
			e.model(p.spriteOf(q), q.X, q.Y, q.Z, q.Face, 1)
		}
	}
	shots := p.scene.Shots()
	for i := range shots {
		s := &shots[i]
		at, size := p.shotAt(s), s.Size/4
		if sp := p.a.models.sprites[s.Model+"/idle"]; sp != nil {
			sp.SetFrame(p.ticks / 4 % 6)
			e.model(sp, at[0], at[1], at[2]-4*size, float64(p.ticks)*0.2, size)
		} else {
			c := rgb(s.Color, 255)
			e.cubes = append(e.cubes, cube{x: at[0], y: at[1], z: at[2], r: s.Size * 0.8, col: [3]float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255}})
		}
	}
}

// lamp is something that shines, on what is around it and into the eye.
type lamp struct {
	x, y, z, r float64
	col        [3]float32
	halo       float32 // how much of it is seen as a glow in the air
}

const eyeLamps = 16 // that shine on the land

// gatherLamps collects what shines, what matters most here first.
func (p *play) gatherLamps(s *sight) {
	e := p.eye
	e.lamps = e.lamps[:0]
	for i := range e.slots {
		q := &e.slots[i]
		if q.c == nil {
			continue
		}
		dim := min(1, float32(26)/float32(max(1, len(q.glows))))
		for _, g := range q.glows {
			k := min(1, 0.1+g.n/60)
			f := k * (0.9 + 0.12*float32(math.Sin(float64(p.ticks)*0.23+g.x*3+g.y)))
			e.lamps = append(e.lamps, lamp{g.x, g.y, g.z + 1, 7 + 11*float64(k), [3]float32{g.r * f, g.g * f, g.b * f}, 0.22 * dim})
		}
	}
	tint := func(c uint32, k float32) [3]float32 {
		q := rgb(c, 255)
		return [3]float32{float32(q.R) / 255 * k, float32(q.G) / 255 * k, float32(q.B) / 255 * k}
	}
	shots := p.scene.Shots()
	for i := range shots {
		if o := &shots[i]; o.Glow > 0 {
			at := p.shotAt(o)
			e.lamps = append(e.lamps, lamp{at[0], at[1], at[2], o.Glow * 1.6, tint(o.Color, 1.2), 0.5})
		}
	}
	for _, f := range p.flash {
		e.lamps = append(e.lamps, lamp{f.x, f.y, f.z, f.r * (1 + f.age), tint(f.col, float32(1.6*(1-f.age)*(1-f.age))), 0.6})
	}
	worth := func(l *lamp) float64 {
		d := math.Hypot(math.Hypot(l.x-s.at[0], l.y-s.at[1]), l.z-s.at[2])
		return float64(l.col[0]+l.col[1]+l.col[2]) * l.r / (d + l.r)
	}
	slices.SortStableFunc(e.lamps, func(a, b lamp) int {
		if x, y := worth(&a), worth(&b); x > y {
			return -1
		} else if x < y {
			return 1
		}
		return 0
	})
	e.lamps = e.lamps[:min(len(e.lamps), 300)]
}

// drawThings draws what was gathered over the land, the farthest first.
func (e *eye) drawThings(dst *ebiten.Image, s *sight, same map[string]any) {
	e.v, e.ix = e.v[:0], e.ix[:0]
	op := &ebiten.DrawTrianglesShaderOptions{Uniforms: same, Images: [4]*ebiten.Image{e.land}}
	flush := func() {
		if len(e.ix) > 0 {
			dst.DrawTrianglesShader(e.v, e.ix, e.things, op)
		}
		e.v, e.ix = e.v[:0], e.ix[:0]
	}
	add := func(x, y, z, r, ball float64, c [3]float32, a float32) {
		x0, y0, x1, y1, ok := s.frame(x, y, z, ball)
		if !ok {
			return
		}
		if len(e.v) > 60000 {
			flush()
		}
		n := uint16(len(e.v))
		v := ebiten.Vertex{ColorR: c[0], ColorG: c[1], ColorB: c[2], ColorA: a,
			Custom0: float32(x - s.at[0]), Custom1: float32(y - s.at[1]), Custom2: float32(z - s.at[2]), Custom3: float32(r)}
		for _, q := range [4][2]float64{{x0, y0}, {x1, y0}, {x0, y1}, {x1, y1}} {
			v.DstX, v.DstY = float32(q[0]), float32(q[1])
			e.v = append(e.v, v)
		}
		e.ix = append(e.ix, n, n+1, n+2, n+1, n+2, n+3)
	}

	// Sorted by counting how many are at each distance, in quarters of a voxel.
	most := int(4*s.far) + 1
	if len(e.count) < most+1 {
		e.count = make([]int, most+1)
	}
	clear(e.count)
	for i := range e.cubes {
		c := &e.cubes[i]
		c.far = min(most, int(4*math.Sqrt((c.x-s.at[0])*(c.x-s.at[0])+(c.y-s.at[1])*(c.y-s.at[1])+(c.z-s.at[2])*(c.z-s.at[2]))))
		e.count[c.far]++
	}
	n := 0
	for d := most; d >= 0; d-- {
		e.count[d], n = n, n+e.count[d]
	}
	e.sorted = slices.Grow(e.sorted[:0], n)[:n]
	for i := range e.cubes {
		d := e.cubes[i].far
		e.sorted[e.count[d]] = int32(i)
		e.count[d]++
	}
	for _, i := range e.sorted {
		if c := &e.cubes[i]; c.far < most {
			add(c.x, c.y, c.z, c.r, c.r*1.74, c.col, 1)
		}
	}
	for i := range e.lamps {
		l := &e.lamps[i]
		k := l.halo
		add(l.x, l.y, l.z, l.r, l.r, [3]float32{l.col[0] * k, l.col[1] * k, l.col[2] * k}, 0)
	}
	flush()
}

// solid copies a picture whose alpha means something else.
var solid = ebiten.Blend{
	BlendFactorSourceRGB: ebiten.BlendFactorOne, BlendFactorSourceAlpha: ebiten.BlendFactorZero,
	BlendFactorDestinationRGB: ebiten.BlendFactorZero, BlendFactorDestinationAlpha: ebiten.BlendFactorOne,
	BlendOperationRGB: ebiten.BlendOperationAdd, BlendOperationAlpha: ebiten.BlendOperationAdd,
}

func (p *play) drawEye(dst *ebiten.Image) {
	e := p.eye
	t := float64(p.ticks)
	s := p.sight(p.turn+p.shake*0.002*math.Sin(t*1.9), e.pitch+p.shake*0.0014*math.Sin(t*2.7+1))
	if e.land == nil || e.land.Bounds().Dx() != p.a.w || e.land.Bounds().Dy() != p.a.h {
		if e.land != nil {
			e.land.Deallocate()
		}
		e.land = own(p.a.w, p.a.h)
	}
	p.gatherCubes()
	p.gatherLamps(&s)

	const wide = eyeChunks * tile
	in := func(v float64) float32 { return float32(v - math.Floor(v/wide)*wide) }
	vec := func(v [3]float64, k float64) []float32 {
		return []float32{float32(v[0] * k), float32(v[1] * k), float32(v[2] * k)}
	}
	var lights, tints [4 * eyeLamps]float32
	for i, l := range e.lamps[:min(len(e.lamps), eyeLamps)] {
		copy(lights[4*i:], []float32{float32(l.x - s.at[0]), float32(l.y - s.at[1]), float32(l.z - s.at[2]), float32(l.r)})
		copy(tints[4*i:], l.col[:])
	}
	same := map[string]any{"Ahead": vec(s.ahead, 1), "Right": vec(s.right, s.u), "Up": vec(s.up, s.v), "Far": float32(s.far)}
	op := &ebiten.DrawTrianglesShaderOptions{Blend: ebiten.BlendCopy, Images: [4]*ebiten.Image{e.voxels, e.blocks, e.pal},
		Uniforms: map[string]any{"Eye": []float32{in(s.at[0]), in(s.at[1]), float32(s.at[2])}, "Lights": lights[:], "Tints": tints[:]}}
	for k, v := range same {
		op.Uniforms[k] = v
	}
	w, h := float32(p.a.w), float32(p.a.h)
	e.land.DrawTrianglesShader([]ebiten.Vertex{{}, {DstX: w}, {DstY: h}, {DstX: w, DstY: h}}, []uint16{0, 1, 2, 1, 2, 3}, e.shader, op)

	dst.Fill(color.Black)
	dst.DrawImage(e.land, &ebiten.DrawImageOptions{Blend: solid})
	e.drawThings(dst, &s, same)
	p.drawGains(dst, func(x, y, z float64) (float64, float64, bool) {
		sx, sy, d := s.project(x, y, z)
		return sx, sy, d > 1
	})
	p.drawCross(dst)
}

// drawCross marks the middle of the view, faintly if nothing is there to aim at.
func (p *play) drawCross(dst *ebiten.Image) {
	x, y := float32(p.a.w/2), float32(p.a.h/2)
	c := color.NRGBA{255, 255, 255, 230}
	if !p.aimed {
		c.A = 90
	}
	for _, d := range [4][2]float32{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		ax, ay := x+3*d[0], y+3*d[1]
		w, h := 1+3*max(d[0], -d[0]), 1+3*max(d[1], -d[1])
		ax, ay = min(ax, ax+3*d[0]), min(ay, ay+3*d[1])
		vector.FillRect(dst, ax+1, ay+1, w, h, color.NRGBA{0, 0, 0, c.A / 2}, false)
		vector.FillRect(dst, ax, ay, w, h, c, false)
	}
}
