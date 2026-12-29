package game

import (
	"math"

	"cinderbox/internal/sim"
)

// How a player moves, in voxels and seconds.
const (
	walkSpeed = 26.0
	flySpeed  = 60.0
	jumpSpeed = 34.0
	pull      = 85.0 // of gravity
	climb     = 3    // height walked up without a jump
)

// blocked reports whether a body at a place would be in something hard.
func (g *Game) blocked(x, y, z float64) bool {
	mats := g.Engine.Rules.Materials
	x0, x1 := int(math.Floor(x-Half)), int(math.Floor(x+Half))
	y0, y1 := int(math.Floor(y-Half)), int(math.Floor(y+Half))
	for k := int(math.Floor(z)); k <= int(math.Floor(z+Tall-0.01)); k++ {
		for j := y0; j <= y1; j++ {
			for i := x0; i <= x1; i++ {
				if n := mats[g.w.Get(i, j, k).Mat()].Kind; n == sim.Solid || n == sim.Powder {
					return true
				}
			}
		}
	}
	return false
}

func (g *Game) walk(p *Player, in Input) {
	mx, my := in.Move[0], in.Move[1]
	if l := math.Hypot(mx, my); l > 1 {
		mx, my = mx/l, my/l
	} else if math.IsNaN(l) {
		mx, my = 0, 0
	}
	p.Walking = mx != 0 || my != 0
	if p.Walking && !p.Casting {
		p.Face = math.Atan2(my, mx)
	}
	if g.w.Chunk(ChunkAt(p.X, p.Y)) == nil {
		return // nothing to stand on yet
	}
	p.Flying = in.Fly && g.soars
	if p.Flying {
		p.vx, p.vy, p.vz = mx*flySpeed, my*flySpeed, 0
		if in.Up {
			p.vz = flySpeed * 0.7
		}
		if in.Down {
			p.vz = -flySpeed * 0.7
		}
		p.X += p.vx * dt
		p.Y += p.vy * dt
		p.Z = min(max(p.Z+p.vz*dt, 1), sim.Height+20)
		return
	}

	wet := g.at(p.X, p.Y, p.Z+4) == sim.Liquid
	speed, grip := walkSpeed, 0.35
	if wet {
		speed = walkSpeed * 0.6
	}
	if !p.ground && !wet {
		grip = 0.1
	}
	p.vx += (mx*speed - p.vx) * grip
	p.vy += (my*speed - p.vy) * grip
	switch {
	case wet:
		want := 4.0 // floats up slowly
		if in.Up {
			want = 18
		}
		p.vz += (want - p.vz) * 0.2
	case in.Up && p.ground:
		p.vz = jumpSpeed
	default:
		p.vz = max(p.vz-pull*dt, -110)
	}

	// Buried, by sand or a wall: work upwards.
	if g.blocked(p.X, p.Y, p.Z) {
		if p.Z < sim.Height {
			p.Z = math.Floor(p.Z) + 1
		}
		p.vx, p.vy, p.vz = p.vx*0.5, p.vy*0.5, max(p.vz, 0)
		return
	}
	n := int(max(math.Abs(p.vx), math.Abs(p.vy), math.Abs(p.vz))*dt/0.9) + 1
	k := dt / float64(n)
	p.ground = false
	for range n {
		g.slide(p, p.vx*k, 0)
		g.slide(p, 0, p.vy*k)
		z := p.Z + p.vz*k
		switch {
		case !g.blocked(p.X, p.Y, z):
			p.Z = z
		case p.vz <= 0:
			if f := math.Floor(p.Z); !g.blocked(p.X, p.Y, f) {
				p.Z = f
			}
			p.ground, p.vz = true, 0
		default:
			p.vz = 0
		}
	}
}

// slide moves a player sideways, up small steps if need be.
func (g *Game) slide(p *Player, dx, dy float64) {
	if dx == 0 && dy == 0 {
		return
	}
	for up := 0.0; up <= climb; up++ {
		if z := math.Floor(p.Z) + up; up == 0 && !g.blocked(p.X+dx, p.Y+dy, p.Z) {
			p.X, p.Y = p.X+dx, p.Y+dy
			return
		} else if up > 0 && !g.blocked(p.X+dx, p.Y+dy, z) && !g.blocked(p.X, p.Y, z) {
			p.X, p.Y, p.Z = p.X+dx, p.Y+dy, z
			return
		}
	}
	if dx != 0 {
		p.vx = 0
	}
	if dy != 0 {
		p.vy = 0
	}
}
