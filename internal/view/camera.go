package view

import (
	"math"

	"cinderbox/internal/sim"
)

// The camera looks down at an angle, its pitch. Thirty degrees is the
// isometric view of pixel art: the ground is squashed to half. It stops short
// of level, where the land would end before the screen does, and of straight
// down, where nothing has a height.
const (
	pitch0   = math.Pi / 6
	pitchMin = 20 * math.Pi / 180
	pitchMax = 80 * math.Pi / 180
)

// camera turns places in the world into places on the screen.
type camera struct {
	x, y, z  float64 // what is in the middle of the screen
	angle    float64 // around the vertical
	pitch    float64 // down from level
	scale    float64 // pixels along a voxel's edge
	w, h     int
	sin, cos float64

	squash float64 // how deep the ground is drawn...
	rise   float64 // ...and how tall what stands on it, for each voxel
	slices int     // drawn for each layer of voxels, so that walls have no gaps
}

func (c *camera) set(w, h int) {
	c.w, c.h = w, h
	c.sin, c.cos = math.Sincos(c.angle)
	c.squash, c.rise = math.Sincos(c.pitch)
	c.slices = 2
	if c.rise > 2*c.squash {
		c.slices = maxSlices
	}
}

// project gives the place on the screen of a place in the world.
func (c *camera) project(x, y, z float64) (float64, float64) {
	x, y = (x-c.x)*c.scale, (y-c.y)*c.scale
	return float64(c.w)/2 + x*c.cos - y*c.sin, float64(c.h)/2 + (x*c.sin+y*c.cos)*c.squash - (z-c.z)*c.scale*c.rise
}

// ground gives the place in the world that is at a place on the screen, for
// a height.
func (c *camera) ground(sx, sy, z float64) (float64, float64) {
	u := sx - float64(c.w)/2
	v := (sy - float64(c.h)/2 + (z-c.z)*c.scale*c.rise) / c.squash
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
	return sx+r > 0 && sx-r < float64(c.w) && bottom+r*c.squash > 0 && top-r*c.squash < float64(c.h)
}

// hides reports whether something stands between the camera and a place. what
// says which voxels can't be seen through. Near the place itself nothing
// counts, or the ground underfoot would. Nothing stands higher than high.
func (c *camera) hides(x, y, z, near, high float64, what func(x, y, z int) bool) bool {
	// Towards the camera is towards the bottom of the screen, and up.
	d := [3]float64{c.sin * c.rise, c.cos * c.rise, c.squash}
	from := near / max(c.rise, 0.3)
	at := [3]float64{x + d[0]*from, y + d[1]*from, z + d[2]*from}
	found := false
	// Voxel by voxel, missing none, or thin roofs would hide nothing.
	walk(at, d, func(x, y, z int, _ float64) bool {
		if float64(z) >= high {
			return true
		}
		found = what(x, y, z)
		return found
	})
	return found
}

// walk goes along a line from voxel to voxel until stop says so. far is how
// far along each is entered, in lengths of d.
func walk(at, d [3]float64, stop func(x, y, z int, far float64) bool) {
	var v, way [3]int
	var next, each [3]float64 // how far to the next border, and between two
	for i := range 3 {
		v[i], way[i] = int(math.Floor(at[i])), 1
		room := float64(v[i]) + 1 - at[i]
		if d[i] < 0 {
			way[i], room = -1, 1-room
		}
		each[i] = 1 / max(math.Abs(d[i]), 1e-9)
		next[i] = room * each[i]
	}
	for far := 0.0; !stop(v[0], v[1], v[2], far); {
		i := 0
		if next[1] < next[i] {
			i = 1
		}
		if next[2] < next[i] {
			i = 2
		}
		v[i] += way[i]
		far = next[i]
		next[i] += each[i]
	}
}
