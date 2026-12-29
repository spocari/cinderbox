package sim

import "math"

// Swallow draws the world towards a place, for one step. Debris within reach
// turns there and is gone once it is within core. On n lines outwards, in
// directions by chance, the first voxel that is no gas comes loose and follows.
// It gives how many did.
func (w *World) Swallow(x, y, z, core, reach, n int) int {
	const pull = 5 * one / 2 // voxels a step
	core, reach = max(core, 1), min(reach, MaxBlast)
	at := [3]int64{int64(x*one + one/2), int64(y*one + one/2), int64(z*one + one/2)}
	aim := func(d *Debris) (far int) {
		// In 256ths of a voxel, so that the squares fit.
		dx, dy, dz := (at[0]-d.X)>>8, (at[1]-d.Y)>>8, (at[2]-d.Z)>>8
		if max(dx, -dx, dy, -dy, dz, -dz) > int64(reach)<<8 {
			return reach + 1
		}
		l := max(1, int64(math.Sqrt(float64(dx*dx+dy*dy+dz*dz))))
		if l <= int64(reach)<<8 {
			d.vx, d.vy, d.vz = dx*pull/l, dy*pull/l, dz*pull/l
		}
		return int(l >> 8)
	}
	kept := w.debris[:0]
	for _, d := range w.debris {
		if aim(&d) >= core {
			kept = append(kept, d)
		}
	}
	w.debris = kept

	took := 0
	const fine = 1000
	for range min(n, 4000) {
		ux, uy, uz := w.RandN(2*fine+1)-fine, w.RandN(2*fine+1)-fine, w.RandN(2*fine+1)-fine
		l2 := ux*ux + uy*uy + uz*uz
		if l2 == 0 || l2 > fine*fine {
			continue // or the corners of the cube would get more
		}
		l := max(1, int(math.Sqrt(float64(l2))))
		for s := core + 1; s <= reach; s++ {
			i, j, k := x+ux*s/l, y+uy*s/l, z+uz*s/l
			if k <= 0 || !w.In(i, j, min(k, Height-1)) {
				break
			}
			if k >= Height {
				if uz >= 0 {
					break
				}
				continue
			}
			v := w.Get(i, j, k)
			m := &w.Rules.Materials[v.Mat()]
			if m.Kind == Empty || m.Kind == Gas {
				continue
			}
			if m.Hardness == 65535 {
				break
			}
			w.find(i, j).put(i&chunkMask, j&chunkMask, k, 0)
			took++
			if len(w.debris) < MaxDebris {
				if m.Kind == Solid {
					v = Cell(m.Breaks) | v&tintMask
				}
				d := Debris{X: int64(i*one + one/2), Y: int64(j*one + one/2), Z: int64(k*one + one/2), Cell: v}
				aim(&d)
				w.debris = append(w.debris, d)
			}
			break
		}
	}
	return took
}
