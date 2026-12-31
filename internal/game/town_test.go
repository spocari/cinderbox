package game

import (
	"testing"

	"cinderbox/internal/gen"
	"cinderbox/internal/sim"
	"cinderbox/internal/store"
)

// townOf finds a town of a kind.
func townOf(t *testing.T, g *Game, name string) *gen.Site {
	t.Helper()
	for k := range 200 * 200 {
		if s := g.gen.TownAt((k%200-100)*40, (k/200-100)*40); s != nil && s.Name == name {
			return s
		}
	}
	t.Fatal("there is no " + name)
	return nil
}

func TestWalkIntoTheCity(t *testing.T) {
	g := open(t, store.Memory{}, "Meadows")
	id := join(t, g, "a")
	s := townOf(t, g, "city")
	p := g.players[0]
	p.X, p.Y = float64(s.X-s.Radius-18), float64(s.Y)+0.5
	g.stream(1 << 30)
	p.Z = float64(g.gen.Top(s.X-s.Radius-18, s.Y) + 1)
	for range 30 * 8 {
		g.Step(map[uint8]Input{id: {Move: [2]float64{1, 0}}})
	}
	if d := p.X - float64(s.X); d < -float64(s.Square) {
		t.Fatalf("stopped %.0f from the middle", d)
	}
	if n := g.w.Bodies(); n != 0 {
		t.Errorf("%d pieces fall in a city nobody touched", n)
	}
}

// Every house can be walked into, and what has stairs climbed.
func TestHousesAreOpen(t *testing.T) {
	g := open(t, store.Memory{}, "Proving ground")
	join(t, g, "a")
	p := g.players[0]
	g.stream(1 << 30)
	top := g.gen.Top(0, 0)
	spec, err := SpecOf(g.Engine, "Wildlands") // it has every town there is
	if err != nil {
		t.Fatal(err)
	}
	stairs := map[int]int{} // storeys climbed, by height of the house
	for _, town := range spec.Towns.Kinds {
		for hi, h := range town.Houses {
			for v, st := range h.Stamps {
				at := func(i int, z int) (int, int, int) { return i%st.W - st.W/2, i/st.W%st.D - st.D/2, top + 1 - h.Sink + z }
				for i, m := range st.Cells {
					if x, y, z := at(i, i/st.W/st.D); m > 0 {
						g.w.Set(x, y, z, sim.Mat(m))
					}
				}
				if st.H != 32 && st.H != 9 { // the watchtower and tents have no door
					p.X, p.Y, p.Z = 0.5, float64(-st.D/2-6), float64(top+1)
					p.vx, p.vy, p.vz = 0, 0, 0
					for range 45 {
						g.walk(p, Input{Move: [2]float64{0, 1}})
					}
					if p.Y < float64(-st.D/2)+4 {
						t.Errorf("%s, house %d, variant %d: stopped at %.1f of %d", town.Name, hi, v, p.Y, -st.D/2)
					}
					// To the back, into the corner, up the steps.
					for _, w := range [][2]float64{{-1, 0}, {0, 1}, {-1, 0}, {1, 0}, {1, 0}} {
						for range 25 {
							g.walk(p, Input{Move: w})
						}
					}
					if p.Z > float64(top+10) {
						stairs[st.H]++
					}
				}
				for i := range st.Cells {
					x, y, z := at(i, i/st.W/st.D)
					m := sim.Air
					if z <= top {
						m = g.w.Get(20, 20, z).Mat()
					}
					g.w.Set(x, y, z, m)
				}
			}
		}
	}
	for _, h := range []int{37, 36, 41, 40} { // timber, town and great houses, inns
		if stairs[h] == 0 {
			t.Errorf("nobody got upstairs in a house %d high; climbed %v", h, stairs)
		}
	}
}
