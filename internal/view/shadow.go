package view

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"cinderbox/internal/sim"
)

// Under each player lies a round shadow, straight down whatever the sun does,
// to show what they are over. It is drawn on the tops of voxels, among the
// layers. A dark spot is easily lost on dark ground or behind something, so the
// place has a line around it too while the player is in the air.

// shadowWide is how far the shadow reaches from the middle, in voxels.
const shadowWide = 2.6

// spot is the top of a voxel that the shadow falls on.
type spot struct {
	x, y, z int
	a       float32 // how dark, or how bright a mark
}

// under finds the first voxel below a height that isn't air or gas, or -1.
func (p *play) under(x, y int, foot float64) int {
	w := p.scene.World()
	if !w.In(x, y, 0) {
		return -1
	}
	z := min(int(math.Floor(foot+0.5)), sim.Height, p.land.cut) - 1
	for ; z >= 0; z-- {
		if k := w.Rules.Materials[w.Get(x, y, z).Mat()].Kind; k != sim.Empty && k != sim.Gas {
			break
		}
	}
	return z
}

// findShadows finds where the players' shadows fall.
func (p *play) findShadows() {
	p.spots, p.marks = p.spots[:0], p.marks[:0]
	high := 0
	for _, q := range p.parts {
		high = max(high, q.high+1)
	}
	ps := p.scene.Players()
	for i := range ps {
		x, y, foot := p.placeOf(&ps[i])
		mx, my := int(math.Floor(x)), int(math.Floor(y))
		n := int(math.Ceil(shadowWide))
		for j := my - n; j <= my+n; j++ {
			for i := mx - n; i <= mx+n; i++ {
				d := math.Hypot(float64(i)+0.5-x, float64(j)+0.5-y) / shadowWide
				if d >= 1 {
					continue
				}
				if z := p.under(i, j, foot); z >= 0 {
					p.spots = append(p.spots, spot{i, j, z, float32(0.72 - 0.36*d*d)})
				}
			}
		}
		z := p.under(mx, my, foot)
		if z < 0 || foot-float64(z+1) <= 1.5 {
			continue
		}
		a := float32(0.55)
		if p.cam.hides(float64(mx)+0.5, float64(my)+0.5, float64(z)+1, 0.6, float64(high), p.land.opaqueAt) {
			a = 1
		}
		p.marks = append(p.marks, spot{mx, my, z, a})
	}
}

// drawShadows draws what lies on one layer, once that is drawn.
func (p *play) drawShadows(dst *ebiten.Image, z int) {
	m := p.a.models
	m.v, m.ix = m.v[:0], m.ix[:0]
	top := float64(z) + float64(p.cam.slices-1)/float64(p.cam.slices) // where the last slice is
	for _, s := range p.spots {
		if s.z != z {
			continue
		}
		n := uint16(len(m.v))
		for _, d := range [4][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
			x, y := p.cam.project(float64(s.x+d[0]), float64(s.y+d[1]), top)
			m.v = append(m.v, ebiten.Vertex{DstX: float32(x), DstY: float32(y), SrcX: 1, SrcY: 1, ColorA: s.a})
		}
		m.ix = append(m.ix, n, n+1, n+2, n+1, n+2, n+3)
	}
	if len(m.ix) > 0 {
		dst.DrawTriangles(m.v, m.ix, m.white, nil)
	}
}

// drawMarks draws the lines around the places below players in the air, over
// everything.
func (p *play) drawMarks(dst *ebiten.Image) {
	for _, s := range p.marks {
		p.square(dst, s.x, s.y, s.z, color.NRGBA{255, 214, 102, uint8(255 * s.a)})
	}
}

// square draws a line around a voxel's top and those next to it.
func (p *play) square(dst *ebiten.Image, x, y, z int, c color.NRGBA) {
	const r = 1
	var px, py [4]float32
	for i, d := range [4][2]int{{-r, -r}, {r + 1, -r}, {r + 1, r + 1}, {-r, r + 1}} {
		u, v := p.cam.project(float64(x+d[0]), float64(y+d[1]), float64(z+1))
		px[i], py[i] = float32(u), float32(v)
	}
	for i := range 4 {
		j := (i + 1) % 4
		vector.StrokeLine(dst, px[i], py[i], px[j], py[j], 1, c, false)
	}
}
