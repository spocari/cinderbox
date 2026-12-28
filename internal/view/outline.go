package view

import (
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kettek/ebistack"

	"cinderbox/internal/game"
)

// Players are drawn among the layers of the land, so what stands before them
// covers them. The part that is covered shows as an outline.

// outlineCell is how finely covered and uncovered are told apart, in pixels.
const outlineCell = 3

// run is a stretch of cells that are covered.
type run struct{ x0, x1, y int }

// covered finds which cells of a picture w×h pixels, whose foot is at
// (footX, footY) in it, are behind something. Each cell stands for the place
// there on an upright plane through the player that faces the camera.
func (p *play) covered(x, y, z float64, w, h int, footX, footY float64, out []run) []run {
	c := &p.cam
	high := 0
	for _, q := range p.parts {
		high = max(high, q.high+1)
	}
	for cy := 0; cy < h; cy += outlineCell {
		up := max(0.4, (footY-float64(cy)-outlineCell/2)/(c.scale*c.rise))
		if up > game.Tall+4 {
			continue
		}
		start := -1
		for cx := 0; cx < w+outlineCell; cx += outlineCell { // one more, to end a run at the edge
			hidden := false
			if cx < w {
				side := (float64(cx) + outlineCell/2 - footX) / c.scale
				hidden = c.hides(x+c.cos*side, y-c.sin*side, z+up, 1.3, float64(high), p.land.opaqueAt)
			}
			switch {
			case hidden && start < 0:
				start = cx
			case !hidden && start >= 0:
				out = append(out, run{start, min(cx, w), cy})
				start = -1
			}
		}
	}
	return out
}

func (p *play) drawOutlines(dst *ebiten.Image) {
	ps := p.scene.Players()
	for i := range ps {
		p.drawOutline(dst, &ps[i])
	}
}

func (p *play) drawOutline(dst *ebiten.Image, q *game.Player) {
	m, c := p.a.models, &p.cam
	x, y, z := p.placeOf(q)
	// Room for the model at any angle, staff and hat too, and the line
	// around it.
	w := int(math.Ceil(7.6*c.scale)) + 4
	below := float64(w) / 2 * c.squash
	h := int(math.Ceil(13*c.scale*c.rise+2*below)) + 4
	footX, footY := float64(w)/2, float64(h)-below-2
	sx, sy := c.project(x, y, z)
	left, top := math.Round(sx-footX), math.Round(sy-footY)
	if left > float64(c.w) || top > float64(c.h) || left+float64(w) < 0 || top+float64(h) < 0 {
		return
	}
	p.runs = p.covered(x, y, z, w, h, footX, footY, p.runs[:0])
	if len(p.runs) == 0 {
		return
	}

	// The shape in white, then the same moved by a pixel each way with the
	// shape itself taken out.
	if m.body == nil || m.body.Bounds().Dx() < w || m.body.Bounds().Dy() < h {
		m.body, m.edge = ebiten.NewImage(w, h), ebiten.NewImage(w, h)
	}
	m.body.Clear()
	m.edge.Clear()
	m.shape(c, p.spriteOf(q), q.Face, sx-left, sy-top)
	for _, d := range [4][2]float64{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(d[0], d[1])
		m.edge.DrawImage(m.body, op)
	}
	m.edge.DrawImage(m.body, &ebiten.DrawImageOptions{Blend: ebiten.BlendDestinationOut})

	for _, r := range p.runs {
		part := image.Rect(r.x0, r.y, r.x1, min(r.y+outlineCell, h))
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(left+float64(r.x0), top+float64(r.y))
		fill := *op
		fill.ColorScale.Scale(0.1, 0.12, 0.2, 0.28)
		dst.DrawImage(m.body.SubImage(part).(*ebiten.Image), &fill)
		op.ColorScale.Scale(1, 0.88, 0.5, 1)
		dst.DrawImage(m.edge.SubImage(part).(*ebiten.Image), op)
	}
}

// shape draws a model all white, its foot at (footX, footY).
func (m *models) shape(cam *camera, s *ebistack.Sprite, angle, footX, footY float64) {
	for k, slice := range s.Slices() {
		for n := range cam.slices {
			up := (float64(k) + float64(n)/float64(cam.slices)) * modelScale
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(-float64(m.sheet.FrameWidth)/2, -float64(m.sheet.FrameHeight)/2)
			op.GeoM.Scale(cam.scale*modelScale, cam.scale*modelScale)
			op.GeoM.Rotate(cam.angle + angle)
			op.GeoM.Scale(1, cam.squash)
			op.GeoM.Translate(footX, footY-up*cam.scale*cam.rise)
			op.ColorScale.Scale(60, 60, 60, 1) // far past white, for any colour
			m.body.DrawImage(slice.Image, op)
		}
	}
}
