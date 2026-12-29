package game

import (
	"testing"

	"cinderbox/internal/sim"
	"cinderbox/internal/store"
)

// at has a player hover over a place, everything around it loaded.
func hover(t *testing.T, g *Game, x, y int) uint8 {
	t.Helper()
	id := join(t, g, "a")
	p := g.players[0]
	p.X, p.Y, p.Z = float64(x), float64(y), 62
	g.stream(1 << 30)
	return id
}

func scored(g *Game) (sum, n int) {
	for _, e := range g.events {
		if e.Kind == Score {
			sum, n = sum+int(e.Size), n+1
		}
	}
	return
}

func TestDestroyingBuildingsGivesPoints(t *testing.T) {
	files := store.Memory{}
	g := open(t, files, "Meadows")
	s := townOf(t, g, "city")
	id := hover(t, g, s.X, s.Y)
	still := Input{Fly: true}
	for range 30 * 10 {
		g.Step(map[uint8]Input{id: still})
	}
	if g.Points() != 0 || len(g.heaps) != 0 {
		t.Fatalf("%d points for doing nothing, heaps %v", g.Points(), g.heaps)
	}
	f, hello := g.Follow(id)
	m, err := NewMirror(engine(t), hello)
	if err != nil {
		t.Fatal(err)
	}
	fire := spell(t, g, "Fireball")
	sum, shown := 0, 0
	for i := range 30 * 8 {
		g.Step(map[uint8]Input{id: {Fly: true, Pick: fire, Cast: i < 90, Aim: [3]float64{float64(s.X + 44), float64(s.Y + 20 + i/5), float64(s.High + 8)}}})
		n, _ := scored(g)
		sum += n
		show(t, f, m)
		for _, e := range m.Events() {
			if e.Kind == Score {
				shown += int(e.Size)
			}
		}
	}
	if sum < 20 || sum != g.Points() || shown != sum || m.Points() != sum {
		t.Fatalf("%d points made, %d in the total; the other side saw %d and %d", sum, g.Points(), shown, m.Points())
	}
	t.Logf("%d points", sum)

	// Kept, and what is gone gives nothing again.
	if err := g.Save(); err != nil {
		t.Fatal(err)
	}
	want := g.Points() + g.unpaid()
	h := open(t, files, "")
	join(t, h, "a")
	if h.Points() != want {
		t.Fatalf("%d points kept of %d", h.Points(), want)
	}
	for _, c := range h.w.Chunks() {
		w := h.watchOf(c.At)
		for _, e := range c.Delta() {
			if w != nil && w[e.I>>6]>>(e.I&63)&1 != 0 {
				t.Fatalf("chunk %v: voxel %d would count again", c.At, e.I)
			}
		}
	}
}

// Land, trees and what players put there are worth nothing; a voxel of a
// building counts once, however often it is put back.
func TestOnlyBuildingsCount(t *testing.T) {
	g := open(t, store.Memory{}, "Proving ground")
	hover(t, g, 0, 0)
	stone, _ := g.Engine.Rules.Lookup("stone")
	clear := func(x0, x1, y0, y1, z0, z1 int, m sim.Mat) {
		for z := z0; z <= z1; z++ {
			for y := y0; y <= y1; y++ {
				for x := x0; x <= x1; x++ {
					g.w.Set(x, y, z, m)
				}
			}
		}
	}
	wait := func() {
		for range 40 {
			g.Step(nil)
		}
	}
	clear(-8, 8, -8, 8, 17, 24, stone)
	wait()
	clear(-8, 8, -8, 8, 10, 24, sim.Air)
	wait()
	if g.Points() != 0 {
		t.Fatalf("%d points for ground and a wall of one's own", g.Points())
	}

	// The first voxels of a building, taken away and put back.
	type voxel struct {
		x, y, z int
		m       sim.Mat
	}
	var some []voxel
	for _, c := range g.w.Chunks() {
		if !c.Whole() || len(some) > 0 {
			continue
		}
		for i, b := range g.gen.Built(c.At) {
			for k := range 64 {
				if n := i<<6 | k; b>>k&1 != 0 {
					x, y, z := c.X*sim.ChunkSize+n%sim.ChunkSize, c.Y*sim.ChunkSize+n/sim.ChunkSize%sim.ChunkSize, n/sim.ChunkSize/sim.ChunkSize
					some = append(some, voxel{x, y, z, g.w.Get(x, y, z).Mat()})
				}
			}
		}
	}
	if len(some) < 500 {
		t.Fatalf("a building of %d voxels", len(some))
	}
	for round := range 2 {
		for _, v := range some {
			g.w.Set(v.x, v.y, v.z, sim.Air)
		}
		had := g.Points()
		wait()
		if got := g.Points() - had; (got > 0) != (round == 0) {
			t.Errorf("round %d: %d points", round, got)
		}
		for _, v := range some {
			g.w.Set(v.x, v.y, v.z, v.m)
		}
		wait()
	}
}
