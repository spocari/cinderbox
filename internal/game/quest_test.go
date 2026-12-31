package game

import (
	"slices"
	"testing"

	"cinderbox/internal/gen"
	"cinderbox/internal/script"
	"cinderbox/internal/sim"
	"cinderbox/internal/store"
)

func questGame(t *testing.T, files store.Files) *Game {
	t.Helper()
	g, err := Open(engine(t), files, Options{World: "Meadows", Seed: "test", Mode: Destruction, Radius: 4}, func(s string) { t.Error(s) })
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func names(g *Game) (out []string) {
	for i, has := range Known(g.Engine, g) {
		if has {
			out = append(out, g.Engine.Spells[i].Name)
		}
	}
	return
}

func TestSpellsAreEarned(t *testing.T) {
	files := store.Memory{}
	g := questGame(t, files)
	id := join(t, g, "a")
	if n := names(g); !slices.Equal(n, []string{"Fireball", "Water"}) {
		t.Fatalf("players start with %v", n)
	}
	was := edits(g)
	for range 40 {
		g.Step(map[uint8]Input{id: {Pick: spell(t, g, "Dig"), Cast: true, Aim: aim(g, 14, 14)}})
	}
	if edits(g) != was || g.players[0].Casting {
		t.Fatal("a spell not known was cast")
	}

	heard := func(k EventKind) (out []string) {
		for _, e := range g.events {
			if e.Kind == k {
				out = append(out, e.Name)
			}
		}
		return
	}
	g.Meta.Points = 49
	g.Step(nil)
	if n := heard(Learn); n != nil {
		t.Fatalf("%v for 49 points", n)
	}
	g.Meta.Points = 50
	g.Step(nil)
	if n := heard(Learn); !slices.Equal(n, []string{"Dig"}) {
		t.Fatalf("%v for 50 points", n)
	}
	g.Step(nil)
	if n := heard(Learn); n != nil {
		t.Fatalf("%v came twice", n)
	}

	// One tower after the other, taken down as if by a spell.
	f, hello := g.Follow(id)
	m, err := NewMirror(engine(t), hello)
	if err != nil {
		t.Fatal(err)
	}
	p := g.players[0]
	q := g.Engine.Quest
	for range 60 { // no flying yet
		g.Step(map[uint8]Input{id: {Fly: true, Up: true}})
	}
	if p.Flying || p.Z > float64(g.gen.Top(int(p.X), int(p.Y))+20) {
		t.Fatalf("flying at %.0f with %d points", p.Z, g.Points())
	}
	for n := 1; ; n++ {
		goal, ok := Next(g.Engine, g, true, p.X, p.Y)
		if !ok || goal.Part != 0 {
			t.Fatalf("tower %d: none is near, or %.2f of it is gone", n, goal.Part)
		}
		p.X, p.Y, p.Z = float64(goal.X), float64(goal.Y), 62
		g.stream(1 << 30)
		raze := func(z0, z1 int) {
			for z := z0; z <= z1; z++ {
				for y := -12; y <= 12; y++ {
					for x := -12; x <= 12; x++ {
						g.w.Set(goal.X+x, goal.Y+y, z, sim.Air)
					}
				}
			}
		}
		fly := map[uint8]Input{id: {Fly: true}}
		raze(goal.High+36, sim.Height-1)
		g.Step(fly)
		if len(heard(Fell)) != 0 {
			t.Fatal("the tip of the roof is not a tower")
		}
		raze(goal.High+1, sim.Height-1)
		g.Step(fly)
		if n := heard(Fell); !slices.Equal(n, []string{"wizard's tower"}) {
			t.Fatalf("%v fell", n)
		}
		want := g.Engine.Spells[slices.IndexFunc(g.Engine.Spells, func(s script.Spell) bool {
			i := spell(t, g, s.Name)
			return q.Steps[i].Tower == n
		})].Name
		if at := q.Steps[spell(t, g, want)].Points; g.Points() < at { // sealed
			if slices.Contains(names(g), want) {
				t.Fatalf("%s for %d points", want, g.Points())
			}
			g.Meta.Points = at - 1
			g.Step(fly)
			if slices.Contains(names(g), want) != (g.Points() >= at) {
				t.Fatalf("%s for %d points", want, g.Points())
			}
			if g.Points() < at {
				g.Meta.Points = at
				g.Step(fly)
			}
		}
		show(t, f, m)
		learnt, won := heard(Learn), heard(Win)
		if a, b := Known(g.Engine, g), Known(g.Engine, m); !slices.Equal(a, b) {
			t.Fatalf("the other side knows %v, not %v", b, a)
		}
		if !slices.ContainsFunc(m.Events(), func(e Event) bool { return e.Name == want }) {
			t.Fatalf("the other side didn't hear of %s", want)
		}
		if want == g.Engine.Spells[q.Last].Name {
			if want != "Black hole" || !slices.Equal(won, []string{want}) {
				t.Fatalf("the last tower gave %v and %v", learnt, won)
			}
			break
		}
		if !slices.Contains(learnt, want) || won != nil {
			t.Fatalf("tower %d gave %v and %v, should give %s", n, learnt, won, want)
		}
	}

	if g.Step(map[uint8]Input{id: {Fly: true}}); !p.Flying {
		t.Error("no flying at the end")
	}
	// All of it is kept, once what fell is paid for.
	for range 60 {
		g.Step(map[uint8]Input{id: {Fly: true}})
	}
	if err := g.Save(); err != nil {
		t.Fatal(err)
	}
	h, err := Open(engine(t), files, Options{}, func(s string) { t.Error(s) })
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(names(h), names(g)) || h.Meta.Mode != Destruction {
		t.Errorf("kept %v of %v", names(h), names(g))
	}
	join(t, h, "a")
	for range 30 {
		h.Step(nil)
		for _, e := range h.events {
			if e.Kind == Win || e.Kind == Fell {
				t.Errorf("%s is told again", e.Name)
			}
		}
	}
}

func TestFreePlayHasAllSpells(t *testing.T) {
	g := open(t, store.Memory{}, "Meadows")
	if n := len(names(g)); n != len(g.Engine.Spells) {
		t.Errorf("%d spells of %d", n, len(g.Engine.Spells))
	}
	if _, err := Open(g.Engine, store.Memory{}, Options{Mode: "peace"}, nil); err == nil {
		t.Error("there is no peace")
	}
}

// With nothing but fireballs a tower comes down, but not at once.
func TestFireballsFellTowers(t *testing.T) {
	g := questGame(t, store.Memory{})
	s := g.gen.Nearest(0, 0, func(s *gen.Site) bool { return s.Holds })
	id := hover(t, g, s.X-20, s.Y-20)
	fire := spell(t, g, "Fireball")
	mats := g.Engine.Rules.Materials
	var at [3]float64
	for i := range 30 * 60 {
		cast := i%11 == 0
		for k := 0; cast && k < 4000; k++ { // at what still stands, mostly low
			x, y, z := s.X+(k*7+i*13)%19-9, s.Y+(k*11+i*5)%19-9, s.High+2+(k+i)%7
			if k%4 > 1 {
				z = s.High + 1 + (k*3+i)%36
			}
			if mats[g.w.Get(x, y, z).Mat()].Name == "warded stone" {
				at = [3]float64{float64(x), float64(y), float64(z)}
				break
			}
		}
		g.Step(map[uint8]Input{id: {Fly: true, Pick: fire, Cast: cast, Aim: at}})
		if g.Quest().Towers(g.gen) > 0 {
			if i < 30*5 {
				t.Errorf("it took %d steps", i)
			}
			return
		}
	}
	t.Fatalf("it stands after a minute: %v", g.Meta.Sites)
}

// In free play a town falls, too, once, and nothing is earned by it.
func TestTownsFallInFreePlay(t *testing.T) {
	g := open(t, store.Memory{}, "Meadows")
	for _, tower := range []bool{false, true} {
		s := g.gen.Nearest(0, 0, func(s *gen.Site) bool { return s.Holds == tower })
		g.Meta.Sites = append(g.Meta.Sites, Site{X: s.X, Y: s.Y, Lost: need(g.Engine.Quest, s) - 1})
		site := &g.Meta.Sites[len(g.Meta.Sites)-1]
		for i, want := range []int{0, 1, 0} {
			if i == 1 {
				site.Lost++
			}
			g.Step(nil)
			n := 0
			for _, e := range g.events {
				switch e.Kind {
				case Fell:
					n++
				case Learn, Win, Soar:
					t.Errorf("%s was earned", e.Name)
				}
			}
			if n != want {
				t.Errorf("%s, step %d: fell %d times", s.Name, i, n)
			}
		}
	}
}
