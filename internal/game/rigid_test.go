package game

import (
	"testing"

	"cinderbox/internal/sim"
	"cinderbox/internal/store"
)

// A brick tower with its foot shot away goes over, others see the same, and
// a world kept meanwhile has all of it.
func TestTowerFallsForAll(t *testing.T) {
	files := store.Memory{}
	g := open(t, files, "Proving ground")
	id := join(t, g, "a")
	f, hello := g.Follow(id)
	defer f.Stop()
	m, err := NewMirror(g.Engine, hello)
	if err != nil {
		t.Fatal(err)
	}
	brick, _ := g.Engine.Rules.Lookup("brick")
	const x, y, r = 0, -40, 6
	top := g.gen.Top(x, y)
	build := func(z0, z1 int, x1 int, m sim.Mat) {
		for z := z0; z < z1; z++ {
			for j := -r; j <= r; j++ {
				for i := -r; i <= x1; i++ {
					if m == 0 || max(i, -i, j, -j) == r {
						g.w.Set(x+i, y+j, z, m)
					}
				}
			}
		}
	}
	build(top+1, top+31, r, brick)
	step := func(n int) (bodies, bytes int) {
		for range n {
			g.Step(nil)
			b := show(t, f, m)
			bodies, bytes = max(bodies, g.w.Bodies()), max(bytes, b)
		}
		return
	}
	if n, _ := step(60); n != 0 {
		t.Fatal("a whole tower fell")
	}
	build(top+4, top+8, r-1, 0)
	n, bytes := step(40)
	if n == 0 {
		t.Fatal("it stands on one wall")
	}
	if len(m.Flying()) != len(g.Flying()) {
		t.Errorf("the other side sees %d voxels in flight of %d", len(m.Flying()), len(g.Flying()))
	}
	had := g.w.Count(brick)
	if err := g.Save(); err != nil {
		t.Fatal(err)
	}
	g2 := open(t, files, "")
	join(t, g2, "a")
	if got := g2.w.Count(brick); got < had*9/10 {
		t.Errorf("%d bricks kept of %d", got, had)
	}
	step(140)
	if g.w.Bodies() != 0 {
		t.Error("it still moves after six seconds")
	}
	if g.w.Get(x+r, y, top+28).Mat() == brick {
		t.Error("it still stands")
	}
	t.Logf("%d bodies at most, %d bytes a step at most", n, bytes)
}

func show(t *testing.T, f *Follower, m *Mirror) int {
	t.Helper()
	b := f.Frame()
	if err := m.Apply(b); err != nil {
		t.Fatal(err)
	}
	return len(b)
}
