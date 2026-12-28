package view

import (
	"math"

	"cinderbox/internal/sim"
)

// The view is isometric in the way of pixel art: the ground is squashed to
// half, and a voxel's height is that of a cube seen from 30 degrees above.
const (
	squash = 0.5
	rise   = 0.866
)

// camera turns places in the world into places on the screen.
type camera struct {
	x, y, z  float64 // what is in the middle of the screen
	angle    float64
	scale    float64 // pixels along a voxel's edge
	w, h     int
	sin, cos float64
}

func (c *camera) set(w, h int) {
	c.w, c.h = w, h
	c.sin, c.cos = math.Sincos(c.angle)
}

// project gives the place on the screen of a place in the world.
func (c *camera) project(x, y, z float64) (float64, float64) {
	x, y = (x-c.x)*c.scale, (y-c.y)*c.scale
	return float64(c.w)/2 + x*c.cos - y*c.sin, float64(c.h)/2 + (x*c.sin+y*c.cos)*squash - (z-c.z)*c.scale*rise
}

// ground gives the place in the world that is at a place on the screen, for
// a height.
func (c *camera) ground(sx, sy, z float64) (float64, float64) {
	u := sx - float64(c.w)/2
	v := (sy - float64(c.h)/2 + (z-c.z)*c.scale*rise) / squash
	return c.x + (u*c.cos+v*c.sin)/c.scale, c.y + (v*c.cos-u*c.sin)/c.scale
}

// pick finds the voxel seen at a place on the screen: the highest layer that
// has something there. Gas is seen through. Without one it gives the place
// at the height of the camera's middle.
func (c *camera) pick(w *sim.World, sx, sy float64, cut int) (at [3]float64, ok bool) {
	for z := min(cut, sim.Height) - 1; z >= 0; z-- {
		x, y := c.ground(sx, sy, float64(z)+0.5)
		i, j := int(math.Floor(x)), int(math.Floor(y))
		if k := w.Rules.Materials[w.Get(i, j, z).Mat()].Kind; w.In(i, j, z) && k != sim.Empty && k != sim.Gas {
			return [3]float64{x, y, float64(z) + 0.5}, true
		}
	}
	x, y := c.ground(sx, sy, c.z)
	return [3]float64{x, y, c.z}, false
}

// sees reports whether a chunk may be on the screen.
func (c *camera) sees(at sim.At) bool { return c.shows(at, 0, sim.Height) }

// seesPatch is sees for the layers of a chunk that have something to show.
func (c *camera) seesPatch(p *patch) bool { return c.shows(p.c.At, p.low, p.high+1) }

func (c *camera) shows(at sim.At, low, high int) bool {
	x, y := float64(at.X*tile+tile/2), float64(at.Y*tile+tile/2)
	// How far the chunk's corners reach, at this angle.
	r := tile / 2 * c.scale * (math.Abs(c.sin) + math.Abs(c.cos))
	sx, bottom := c.project(x, y, float64(low))
	_, top := c.project(x, y, float64(high))
	return sx+r > 0 && sx-r < float64(c.w) && bottom+r*squash > 0 && top-r*squash < float64(c.h)
}
