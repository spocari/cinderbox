package view

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/kettek/ebistack"

	"cinderbox/assets"
	"cinderbox/internal/game"
	"cinderbox/internal/sim"
)

// models are the voxel models of what moves about, as sprite stacks.
type models struct {
	sheet   ebistack.Sheet
	sprites map[string]*ebistack.Sprite // by model and animation
	light   *ebiten.Image
	white   *ebiten.Image
	v       []ebiten.Vertex
	ix      []uint16
}

func loadModels() (*models, error) {
	m := &models{sprites: map[string]*ebistack.Sprite{}}
	b, err := assets.FS.ReadFile("models.png")
	if err != nil {
		return nil, err
	}
	if m.sheet, err = ebistack.NewSheetFromStaxie(b); err != nil {
		return nil, err
	}
	for _, s := range m.sheet.Stacks {
		for _, a := range s.Animations {
			sp := ebistack.MakeSprite(&m.sheet, s.Name, a.Name)
			m.sprites[s.Name+"/"+a.Name] = &sp
		}
	}
	// A round light, bright in the middle.
	const n = 64
	pix := make([]byte, 4*n*n)
	for y := range n {
		for x := range n {
			d := math.Hypot(float64(x)-n/2+0.5, float64(y)-n/2+0.5) / (n / 2)
			v := byte(255 * math.Pow(max(0, 1-d), 2))
			for k := range 4 {
				pix[4*(y*n+x)+k] = v
			}
		}
	}
	m.light = ebiten.NewImage(n, n)
	m.light.WritePixels(pix)
	m.white = ebiten.NewImage(3, 3)
	m.white.Fill(color.White)
	return m, nil
}

// modelScale is how big a model's voxel is, in the world's.
const modelScale = 0.5

// slab draws the slices of a model that lie in layer z of the world, so that
// the layers above cover them. The model's foot is at x, y, foot. This is
// ebistack.Sprite.Draw taken apart, for one part of the stack at a time.
func (m *models) slab(dst *ebiten.Image, cam *camera, s *ebistack.Sprite, x, y, foot, angle, size float64, z int, alpha float32) {
	step := modelScale * size
	for k, slice := range s.Slices() {
		h := foot + float64(k)*step
		if z >= 0 && int(math.Floor(h)) != z {
			continue
		}
		for half := range 2 {
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(-float64(m.sheet.FrameWidth)/2, -float64(m.sheet.FrameHeight)/2)
			op.GeoM.Scale(cam.scale*step, cam.scale*step)
			op.GeoM.Rotate(cam.angle + angle)
			op.GeoM.Scale(1, squash)
			op.GeoM.Translate(cam.project(x, y, h+float64(half)*step/2))
			if half == 0 {
				op.ColorScale.Scale(0.78, 0.78, 0.8, 1)
			}
			if alpha < 1 {
				op.ColorScale.ScaleAlpha(alpha)
			}
			dst.DrawImage(slice.Image, op)
		}
	}
}

// quad is one voxel in flight, on the screen.
type quad struct {
	x, y    float32
	r, g, b float32
}

func (m *models) quads(dst *ebiten.Image, cam *camera, qs []quad) {
	if len(qs) == 0 {
		return
	}
	w, h := float32(cam.scale*0.6), float32(cam.scale*0.62)
	m.v, m.ix = m.v[:0], m.ix[:0]
	flush := func() {
		if len(m.ix) > 0 {
			dst.DrawTriangles(m.v, m.ix, m.white, nil)
		}
		m.v, m.ix = m.v[:0], m.ix[:0]
	}
	for _, q := range qs {
		if len(m.v) > 60000 {
			flush()
		}
		n := uint16(len(m.v))
		for i, c := range [4][2]float32{{-w, -h}, {w, -h}, {-w, h}, {w, h}} {
			k := float32(1)
			if i > 1 {
				k = 0.72
			}
			m.v = append(m.v, ebiten.Vertex{DstX: q.x + c[0], DstY: q.y + c[1], SrcX: 1, SrcY: 1, ColorR: q.r * k, ColorG: q.g * k, ColorB: q.b * k, ColorA: 1})
		}
		m.ix = append(m.ix, n, n+1, n+2, n+1, n+2, n+3)
	}
	flush()
}

func (m *models) shine(dst *ebiten.Image, x, y, r float64, cr, cg, cb float32) {
	op := &ebiten.DrawImageOptions{Blend: ebiten.BlendLighter, Filter: ebiten.FilterLinear}
	op.GeoM.Translate(-32, -32)
	op.GeoM.Scale(r/32, r/32*0.8)
	op.GeoM.Translate(x, y)
	op.ColorScale.Scale(cr, cg, cb, 0)
	dst.DrawImage(m.light, op)
}

// sort puts debris into the layers it flies through.
func (p *play) sort() {
	for z := range p.quads {
		p.quads[z] = p.quads[z][:0]
	}
	mats := &p.land.mats
	for _, d := range p.scene.Flying() {
		z := int(d.Z >> 16)
		if z < 0 || z >= p.land.cut {
			continue
		}
		x, y := p.cam.project(float64(d.X)/65536, float64(d.Y)/65536, float64(d.Z)/65536)
		if x < -8 || y < -8 || x > float64(p.cam.w)+8 || y > float64(p.cam.h)+8 {
			continue
		}
		c := &mats[d.Cell.Mat()%sim.MaxMaterials].col[d.Cell.Tint()&15]
		p.quads[min(z, sim.Height-1)] = append(p.quads[min(z, sim.Height-1)], quad{float32(x), float32(y), float32(c[0]) / 255, float32(c[1]) / 255, float32(c[2]) / 255})
	}
}

// spriteOf is the stack a player shows now.
func (p *play) spriteOf(q *game.Player) *ebistack.Sprite {
	anim := "idle"
	switch {
	case q.Casting:
		anim = "cast"
	case q.Walking:
		anim = "walk"
	}
	s := p.a.models.sprites["wizard/"+anim]
	ms := map[string]int{"idle": 300, "walk": 90, "cast": 120}[anim]
	s.SetFrame(p.ticks * 1000 / 60 / ms % map[string]int{"idle": 2, "walk": 4, "cast": 2}[anim])
	return s
}

func (p *play) placeOf(q *game.Player) (x, y, z float64) {
	if q.ID == p.me {
		at := p.between(p.from, p.to)
		return at[0], at[1], at[2]
	}
	return q.X, q.Y, q.Z
}

// drawThings draws what stands or flies in one layer.
func (p *play) drawThings(dst *ebiten.Image, z int) {
	last := z == sim.Height-1
	in := func(foot, tall float64) bool {
		return float64(z) <= foot+tall && float64(z)+1 > foot || last && foot+tall >= float64(z)
	}
	layer := z
	ps := p.scene.Players()
	for i := range ps {
		x, y, foot := p.placeOf(&ps[i])
		if !in(foot, 13) {
			continue
		}
		if last {
			layer = -1 // above the world: nothing covers it
			if foot < float64(z)-13 {
				continue
			}
			if foot < float64(z) {
				layer = z
			}
		}
		p.a.models.slab(dst, &p.cam, p.spriteOf(&ps[i]), x, y, foot, ps[i].Face, 1, layer, 1)
	}
	for _, s := range p.scene.Shots() {
		at := [3]float64{s.X, s.Y, s.Z}
		if was, ok := p.was[s.ID]; ok {
			at = p.between(was, at)
		}
		size := s.Size / 4
		if sp := p.a.models.sprites[s.Model+"/idle"]; sp != nil {
			foot := at[2] - 4*size
			if !in(foot, 9*size) {
				continue
			}
			sp.SetFrame(p.ticks / 4 % 6)
			l := z
			if last && foot >= float64(z) {
				l = -1
			}
			p.a.models.slab(dst, &p.cam, sp, at[0], at[1], foot, float64(p.ticks)*0.2, size, l, 1)
		} else if int(at[2]) == z || last && at[2] > float64(z) {
			x, y := p.cam.project(at[0], at[1], at[2])
			vector.FillCircle(dst, float32(x), float32(y), float32(s.Size*p.cam.scale), rgb(s.Color, 255), true)
		}
	}
}

func rgb(c uint32, a uint8) color.NRGBA {
	return color.NRGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), a}
}

// drawLight adds the glow of what burns over everything.
func (p *play) drawLight(dst *ebiten.Image) {
	m, s := p.a.models, p.cam.scale
	on := func(x, y, r float64) bool {
		return x+r > 0 && y+r > 0 && x-r < float64(p.cam.w) && y-r < float64(p.cam.h)
	}
	for _, q := range p.parts {
		for _, g := range q.glows {
			x, y := p.cam.project(g.x, g.y, g.z)
			k := min(1, 0.1+g.n/60)
			r := (7 + 9*float64(k)) * s
			if on(x, y, r) {
				k *= 0.42 + 0.06*float32(math.Sin(float64(p.ticks)*0.23+g.x*3+g.y))
				m.shine(dst, x, y, r, g.r*k, g.g*k, g.b*k)
			}
		}
	}
	for _, o := range p.scene.Shots() {
		if o.Glow <= 0 {
			continue
		}
		at := [3]float64{o.X, o.Y, o.Z}
		if was, ok := p.was[o.ID]; ok {
			at = p.between(was, at)
		}
		c := rgb(o.Color, 255)
		if x, y := p.cam.project(at[0], at[1], at[2]); on(x, y, o.Glow*s) {
			m.shine(dst, x, y, o.Glow*s, float32(c.R)/255*0.8, float32(c.G)/255*0.8, float32(c.B)/255*0.8)
		}
	}
	for _, f := range p.flash {
		x, y := p.cam.project(f.x, f.y, f.z)
		k := float32((1 - f.age) * (1 - f.age))
		c := rgb(f.col, 255)
		m.shine(dst, x, y, f.r*(0.6+0.6*f.age)*s, float32(c.R)/255*k, float32(c.G)/255*k, float32(c.B)/255*k)
	}
	// Whoever is behind something shows through it faintly.
	ps := p.scene.Players()
	for i := range ps {
		if ps[i].ID == p.me {
			x, y, z := p.placeOf(&ps[i])
			m.slab(dst, &p.cam, p.spriteOf(&ps[i]), x, y, z, ps[i].Face, 1, -1, 0.25)
		}
	}
}

// drawAim marks the voxel pointed at.
func (p *play) drawAim(dst *ebiten.Image) {
	if !p.aimed {
		return
	}
	x, y, z := math.Floor(p.aim[0]), math.Floor(p.aim[1]), math.Floor(p.aim[2])+1
	c := color.NRGBA{255, 255, 255, 150}
	const r = 1
	var px, py [4]float32
	for i, d := range [4][2]float64{{-r, -r}, {r + 1, -r}, {r + 1, r + 1}, {-r, r + 1}} {
		u, v := p.cam.project(x+d[0], y+d[1], z)
		px[i], py[i] = float32(u), float32(v)
	}
	for i := range 4 {
		j := (i + 1) % 4
		vector.StrokeLine(dst, px[i], py[i], px[j], py[j], 1, c, false)
	}
}
