package script

import (
	"context"
	"fmt"
	"math"

	"github.com/hajimehoshi/ekuma"

	"cinderbox/internal/gen"
	"cinderbox/internal/sim"
)

type args []ekuma.Value

func (a args) num(i int) float64 {
	if i < len(a) && a[i].Type() == ekuma.TypeNumber {
		if f := a[i].Float(); !math.IsNaN(f) && !math.IsInf(f, 0) {
			return f
		}
	}
	return 0
}

// voxel is a coordinate as a voxel's: rounded down, and kept where int
// conversion means the same on every platform.
func (a args) voxel(i int) int { return int(math.Floor(min(max(a.num(i), -1<<40), 1<<40))) }

func (a args) str(i int) string {
	if i < len(a) && a[i].Type() == ekuma.TypeString {
		return a[i].String()
	}
	return ""
}

func (a args) bool(i int) bool { return i < len(a) && a[i].Truthy() }

// Where a shape may write.
const (
	all = iota
	onlyAir
	onlyStuff
)

func where(s string) (int, error) {
	switch s {
	case "all":
		return all, nil
	case "air":
		return onlyAir, nil
	case "stuff":
		return onlyStuff, nil
	}
	return 0, fmt.Errorf(`where is "all", "air" or "stuff", not %q`, s)
}

func (e *Engine) mat(name string) (sim.Mat, error) {
	m, ok := e.Rules.Lookup(name)
	if !ok {
		return 0, fmt.Errorf("no material is called %q", name)
	}
	return m, nil
}

// canvas is what shapes are drawn on: the world, or a thing being built.
type canvas interface {
	In(x, y, z int) bool
	At(x, y, z int) sim.Mat
	Set(x, y, z int, m sim.Mat)
}

type land struct{ *sim.World }

func (l land) At(x, y, z int) sim.Mat { return l.Get(x, y, z).Mat() }

// block is a thing being built, its middle at 0, 0.
type block struct{ gen.Stamp }

func (b *block) index(x, y, z int) int { return x + b.W/2 + b.W*(y+b.D/2+b.D*z) }
func (b *block) In(x, y, z int) bool {
	return uint(x+b.W/2) < uint(b.W) && uint(y+b.D/2) < uint(b.D) && uint(z) < uint(b.H)
}
func (b *block) At(x, y, z int) sim.Mat {
	if !b.In(x, y, z) {
		return sim.Air
	}
	return sim.Mat(max(0, b.Cells[b.index(x, y, z)]))
}
func (b *block) Set(x, y, z int, m sim.Mat) {
	if b.In(x, y, z) {
		b.Cells[b.index(x, y, z)] = int16(m)
	}
}

// paint writes one voxel of a shape, if it may.
func (e *Engine) paint(w canvas, x, y, z int, m sim.Mat, how int, chance sim.Chance) int {
	if !w.In(x, y, z) {
		return 0
	}
	old := w.At(x, y, z)
	switch {
	case old == m && m != sim.Air,
		old == sim.Bedrock,
		how == onlyAir && old != sim.Air && e.Rules.Materials[old].Kind != sim.Gas,
		how == onlyStuff && old == sim.Air,
		chance < sim.Always && sim.Chance(e.rand()>>48) >= chance:
		return 0
	}
	w.Set(x, y, z, m)
	return 1
}

func (e *Engine) functions(ctx context.Context) ekuma.Value {
	h := e.vm.ValueOf(map[string]any{})
	add := func(name string, f func(a args) (any, error)) {
		_ = h.Set(ctx, name, e.vm.FuncOf(name, func(ctx context.Context, _ ekuma.Value, a []ekuma.Value) (any, error) {
			e.ctx = ctx
			return f(args(a))
		}))
	}
	// needs is add for what needs a world, draws for what needs something to
	// draw on.
	needs := func(name string, f func(w *sim.World, a args) (any, error)) {
		add(name, func(a args) (any, error) {
			if e.host == nil {
				return nil, fmt.Errorf("%s: there is no world yet", name)
			}
			return f(e.host.Sim(), a)
		})
	}
	draws := func(name string, f func(w canvas, a args) (any, error)) {
		add(name, func(a args) (any, error) {
			switch {
			case e.block != nil:
				return f(e.block, a)
			case e.host != nil:
				return f(land{e.host.Sim()}, a)
			}
			return nil, fmt.Errorf("%s: there is no world yet", name)
		})
	}
	add("log", func(a args) (any, error) { e.log(a.str(0)); return nil, nil })
	add("noise", func(a args) (any, error) {
		return gen.Noise(uint32(int32(a.voxel(3))), a.num(0), a.num(1), a.num(2)), nil
	})
	needs("time", func(_ *sim.World, _ args) (any, error) { return e.host.Time(), nil })
	needs("get", func(w *sim.World, a args) (any, error) {
		return e.Rules.Materials[w.Get(a.voxel(0), a.voxel(1), a.voxel(2)).Mat()].Name, nil
	})
	needs("top", func(w *sim.World, a args) (any, error) { return Top(w, a.voxel(0), a.voxel(1)), nil })
	draws("ball", func(w canvas, a args) (any, error) {
		m, err := e.mat(a.str(4))
		if err != nil {
			return nil, err
		}
		how, err := where(a.str(5))
		if err != nil {
			return nil, err
		}
		chance, n := sim.Odds(a.num(6)), 0
		ball(a.num(0), a.num(1), a.num(2), a.num(3), func(x, y, z int) { n += e.paint(w, x, y, z, m, how, chance) })
		return n, nil
	})
	draws("box", func(w canvas, a args) (any, error) {
		m, err := e.mat(a.str(6))
		if err != nil {
			return nil, err
		}
		how, err := where(a.str(7))
		if err != nil {
			return nil, err
		}
		chance, n := sim.Odds(a.num(8)), 0
		if a.num(3)-a.num(0) > 256 || a.num(4)-a.num(1) > 256 {
			return nil, fmt.Errorf("box: at most 256 voxels wide")
		}
		for z := max(0, a.voxel(2)); z <= min(sim.Height-1, a.voxel(5)); z++ {
			for y := a.voxel(1); y <= a.voxel(4); y++ {
				for x := a.voxel(0); x <= a.voxel(3); x++ {
					n += e.paint(w, x, y, z, m, how, chance)
				}
			}
		}
		return n, nil
	})
	draws("cone", func(w canvas, a args) (any, error) {
		m, err := e.mat(a.str(6))
		if err != nil {
			return nil, err
		}
		how, err := where(a.str(7))
		if err != nil {
			return nil, err
		}
		x0, y0, z0, r0, r1, height := a.num(0), a.num(1), a.voxel(2), min(a.num(3), 64), min(a.num(4), 64), a.voxel(5)
		chance, n := sim.Odds(a.num(8)), 0
		for k := range min(height, sim.Height) {
			r := r0 + (r1-r0)*float64(k)/float64(max(1, height-1))
			for y := int(math.Floor(y0 - r)); y <= int(math.Ceil(y0+r)); y++ {
				for x := int(math.Floor(x0 - r)); x <= int(math.Ceil(x0+r)); x++ {
					if dx, dy := float64(x)-x0, float64(y)-y0; dx*dx+dy*dy <= r*r {
						n += e.paint(w, x, y, z0+k, m, how, chance)
					}
				}
			}
		}
		return n, nil
	})
	draws("change", func(w canvas, a args) (any, error) {
		to := map[sim.Mat]sim.Mat{}
		if len(a) < 7 {
			return nil, fmt.Errorf("change: too little")
		}
		for i := range 256 {
			k, err := a[4].Index(e.ctx, i)
			if err != nil {
				return nil, err
			}
			v, err := a[5].Index(e.ctx, i)
			if err != nil {
				return nil, err
			}
			if k.Type() != ekuma.TypeString || v.Type() != ekuma.TypeString {
				break
			}
			from, err := e.mat(k.String())
			if err != nil {
				return nil, err
			}
			if to[from], err = e.mat(v.String()); err != nil {
				return nil, err
			}
		}
		chance, n := sim.Odds(a.num(6)), 0
		ball(a.num(0), a.num(1), a.num(2), a.num(3), func(x, y, z int) {
			if !w.In(x, y, z) {
				return
			}
			if m, ok := to[w.At(x, y, z)]; ok {
				n += e.paint(w, x, y, z, m, all, chance)
			}
		})
		return n, nil
	})
	needs("blast", func(w *sim.World, a args) (any, error) {
		m, err := e.mat(a.str(5))
		if err != nil {
			return nil, err
		}
		w.Blast(a.voxel(0), a.voxel(1), a.voxel(2), a.voxel(3), sim.Shape{Throw: sim.Odds(a.num(4)), Fill: m, FillP: sim.Odds(a.num(6)), Gentle: a.bool(7),
			Force: sim.Chance(256 * min(max(a.num(8)-1, 0), 8)), Boil: sim.Odds(a.num(9))})
		return nil, nil
	})
	needs("fling", func(w *sim.World, a args) (any, error) {
		m, err := e.mat(a.str(6))
		if err != nil {
			return nil, err
		}
		return w.Throw(a.num(0), a.num(1), a.num(2), a.num(3)/StepsPerSecond, a.num(4)/StepsPerSecond, a.num(5)/StepsPerSecond, m), nil
	})
	needs("shower", func(w *sim.World, a args) (any, error) {
		m, err := e.mat(a.str(5))
		if err != nil {
			return nil, err
		}
		r, n := min(a.num(3), 256), 0
		for range min(a.voxel(4), sim.MaxDebris) {
			// Anywhere in the ring's square, the corners left out.
			u, v := float64(w.RandN(1<<20))/(1<<19)-1, float64(w.RandN(1<<20))/(1<<19)-1
			if u*u+v*v <= 1 && w.Throw(a.num(0)+u*r, a.num(1)+v*r, a.num(2), a.num(6)/StepsPerSecond, a.num(7)/StepsPerSecond, a.num(8)/StepsPerSecond, m) {
				n++
			}
		}
		return n, nil
	})
	needs("swallow", func(w *sim.World, a args) (any, error) {
		return w.Swallow(a.voxel(0), a.voxel(1), a.voxel(2), a.voxel(3), a.voxel(4), a.voxel(5)), nil
	})
	needs("shake", func(_ *sim.World, a args) (any, error) {
		e.host.Shake(a.num(0), a.num(1), a.num(2), a.num(3))
		return nil, nil
	})
	needs("shoot", func(_ *sim.World, a args) (any, error) {
		c, err := Color(a.str(10))
		if err != nil {
			return nil, err
		}
		e.host.Shoot(Shot{ID: a.voxelID(0), From: [3]float64{a.num(1), a.num(2), a.num(3)}, To: [3]float64{a.num(4), a.num(5), a.num(6)},
			Speed: a.num(7), Drop: a.num(8), Size: a.num(9), Color: c, Glow: a.num(11), Model: a.str(12), Fuse: a.num(13), Steps: a.bool(14)})
		return nil, nil
	})
	needs("push", func(_ *sim.World, a args) (any, error) {
		e.host.Push(a.num(0), a.num(1), a.num(2), a.num(3), a.num(4))
		return nil, nil
	})
	needs("sound", func(_ *sim.World, a args) (any, error) {
		e.host.Sound(a.str(0), a.num(1), a.num(2), a.num(3), a.num(4))
		return nil, nil
	})
	needs("flash", func(_ *sim.World, a args) (any, error) {
		c, err := Color(a.str(4))
		if err != nil {
			return nil, err
		}
		e.host.Flash(a.num(0), a.num(1), a.num(2), a.num(3), c)
		return nil, nil
	})
	needs("say", func(_ *sim.World, a args) (any, error) { e.host.Say(a.str(0)); return nil, nil })
	return h
}

func (a args) voxelID(i int) int { return int(min(max(a.num(i), 0), 1<<31-1)) }

// StepsPerSecond is how often the world steps.
const StepsPerSecond = 30

func ball(x0, y0, z0, r float64, f func(x, y, z int)) {
	r = min(r, 64)
	x0, y0, z0 = math.Floor(x0), math.Floor(y0), math.Floor(z0)
	n := int(math.Ceil(r))
	for z := -n; z <= n; z++ {
		for y := -n; y <= n; y++ {
			for x := -n; x <= n; x++ {
				if float64(x*x+y*y+z*z) <= r*r+0.5 {
					f(int(x0)+x, int(y0)+y, int(z0)+z)
				}
			}
		}
	}
}

// Top is the height of the highest voxel in a column that isn't air or gas.
// Where nothing is loaded it is the sky.
func Top(w *sim.World, x, y int) int {
	for z := sim.Height - 1; z >= 0; z-- {
		if k := w.Rules.Materials[w.Get(x, y, z).Mat()].Kind; k != sim.Empty && k != sim.Gas {
			return z
		}
	}
	return 0
}
