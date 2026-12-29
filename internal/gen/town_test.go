package gen

import (
	"testing"

	"cinderbox/internal/sim"
)

const (
	tGrass sim.Mat = 4 + iota
	tRoad
	tWall
	tHouse
	tLamp
)

// box is a stamp full of one material, its low y side open in the middle.
func box(w, d, h int, m sim.Mat, door bool) Piece {
	s := Stamp{W: w, D: d, H: h, Cells: make([]int16, w*d*h)}
	for i := range s.Cells {
		s.Cells[i] = int16(m)
		if x, y := i%w, i/w%d; door && y == 0 && x > w/2-3 && x < w/2+3 {
			s.Cells[i] = 0
		}
	}
	return Piece{Stamps: []Stamp{s}}
}

func townSpec() *Spec {
	tower := box(9, 9, 20, tWall, false)
	return &Spec{
		Base: 22, Hills: []Hills{{Scale: 150, Amount: 7}, {Scale: 40, Amount: 3}},
		Layers: []Layer{{Mat: tGrass, Thick: 60}}, Sea: 12, Water: sim.Bedrock,
		Towns: Towns{Every: 300, Chance: 1, Skirt: 20, Kinds: []Town{{
			Name: "walled", Share: 1, Radius: 90, Ways: 2, Gap: 2, Square: 15, Paved: tRoad,
			Street: Street{Mat: tRoad, Wide: 7, Wander: 4}, Lanes: Street{Mat: tRoad, Wide: 5, Wander: 3, Apart: 45},
			Wall:   Wall{Mat: tWall, High: 12, Thick: 3, Gate: 9, Tower: &tower},
			Houses: []House{{Piece: box(15, 13, 14, tHouse, true), Share: 1, Least: 3, To: 1}},
			Along:  []Row{{Piece: box(1, 1, 8, tLamp, false), Every: 7}},
		}}},
	}
}

// sites are the towns of some squares.
func sites(t *testing.T, g *World) []*Site {
	t.Helper()
	var out []*Site
	for y := -3; y < 3; y++ {
		for x := -3; x < 3; x++ {
			if s := g.site(x, y); s != nil {
				out = append(out, s)
			}
		}
	}
	if len(out) < 12 {
		t.Fatalf("only %d towns in 36 squares", len(out))
	}
	return out
}

func TestTownsHaveTheirPlace(t *testing.T) {
	g := &World{Spec: townSpec(), Seed: 3}
	for _, s := range sites(t, g) {
		if off(s.X, s.Y) <= s.reach*inTown {
			t.Errorf("a town at %d, %d stands where players begin", s.X, s.Y)
		}
		e := g.Spec.Towns.Every
		if floor(s.X-s.reach, e) != floor(s.X+s.reach, e) || floor(s.Y-s.reach, e) != floor(s.Y+s.reach, e) {
			t.Errorf("a town at %d, %d reaches over its square", s.X, s.Y)
		}
		for d := -s.reach - 5; d <= s.reach+5; d++ { // level inside, no cliffs around
			a, b := g.Top(s.X+d, s.Y+20), g.Top(s.X+d+1, s.Y+20)
			if max(a-b, b-a) > 2 {
				t.Errorf("a step from %d to %d, %d from the middle", a, b, d)
			}
			if max(d, -d) <= s.Radius && a != s.High {
				t.Errorf("not level %d from the middle: %d, not %d", d, a, s.High)
			}
		}
	}
}

// Every door leads to a street with nothing before it, and no house stands in
// another, in a street or in the wall.
func TestDoorsOpenToStreets(t *testing.T) {
	g := &World{Spec: townSpec(), Seed: 3}
	for _, s := range sites(t, g) {
		house := &s.Houses[0].Stamps[0]
		n := 0
		own := map[[2]int]bool{}
		for _, p := range s.put {
			w, d := p.s.W, p.s.D
			if p.turn&1 != 0 {
				w, d = d, w
			}
			for y := p.y - d/2; y < p.y-d/2+d; y++ {
				for x := p.x - w/2; x < p.x-w/2+w; x++ {
					if own[[2]int{x, y}] {
						t.Fatalf("two things at %d, %d", x, y)
					}
					own[[2]int{x, y}] = true
				}
			}
			if p.s != house {
				continue
			}
			n++
			out := [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}[p.turn]
			door := false
			for r := house.D/2 + 1; r < house.D/2+4; r++ {
				k := *s.at(p.x+out[0]*r-s.X, p.y+out[1]*r-s.Y)
				if k == taken || k == free {
					t.Fatalf("turn %d: %d is before a door", p.turn, k)
				}
				door = true
			}
			var c [sim.ChunkVoxels]sim.Mat
			x, y := p.x+out[0]*(house.D/2), p.y+out[1]*(house.D/2)
			at := sim.ChunkOf(x, y)
			g.Generate(at, &c)
			if m := c[sim.Index(x, y, s.High+3)]; !door || m != sim.Air {
				t.Fatalf("turn %d: the door isn't on the street's side", p.turn)
			}
		}
		if n < 10 {
			t.Errorf("only %d houses", n)
		}
	}
}

// What was made before must not matter, nor who asks first.
func TestTownsDependOnPlaceOnly(t *testing.T) {
	a, b := &World{Spec: townSpec(), Seed: 9}, &World{Spec: townSpec(), Seed: 9}
	const n = 24
	made := make([][sim.ChunkVoxels]sim.Mat, n*n)
	for i := range made {
		a.Generate(sim.At{X: i%n - n/2, Y: i/n - n/2}, &made[i])
	}
	var out [sim.ChunkVoxels]sim.Mat
	for i := len(made) - 1; i >= 0; i-- {
		b.Generate(sim.At{X: i%n - n/2, Y: i/n - n/2}, &out)
		if out != made[i] {
			t.Fatalf("chunk %d differs", i)
		}
	}
}

// What counts as built is made of what the chunk has there, and streets,
// ground and plants aren't.
func TestBuilt(t *testing.T) {
	g := &World{Spec: townSpec(), Seed: 3}
	s := sites(t, g)[0]
	seen := map[sim.Mat]int{}
	var c [sim.ChunkVoxels]sim.Mat
	for x := -4; x <= 4; x++ {
		at := sim.ChunkOf(s.X+x*sim.ChunkSize, s.Y)
		g.Generate(at, &c)
		for i, b := range g.Built(at) {
			for k := range 64 {
				if b>>k&1 != 0 {
					seen[c[i<<6|k]]++
				}
			}
		}
	}
	if seen[tWall] == 0 || seen[tHouse] == 0 || seen[sim.Air]+seen[tGrass]+seen[tRoad] > 0 {
		t.Errorf("built of %v", seen)
	}
}
