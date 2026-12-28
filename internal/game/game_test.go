package game

import (
	"math"
	"testing"
	"time"

	"cinderbox/internal/script"
	"cinderbox/internal/sim"
	"cinderbox/internal/store"
	"cinderbox/rules"
)

func engine(t testing.TB) *script.Engine {
	t.Helper()
	e, err := script.Load(rules.FS, func(s string) { t.Error("script: " + s) })
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func open(t testing.TB, files store.Files, world string) *Game {
	t.Helper()
	g, err := Open(engine(t), files, Options{World: world, Seed: "test", Radius: 4}, func(s string) { t.Error(s) })
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func join(t testing.TB, g *Game, name string) uint8 {
	t.Helper()
	id, err := g.Join(name)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func spell(t testing.TB, g *Game, name string) int {
	t.Helper()
	for i, s := range g.Engine.Spells {
		if s.Name == name {
			return i
		}
	}
	t.Fatal("no spell " + name)
	return 0
}

// aim is a place on the ground.
func aim(g *Game, x, y int) [3]float64 {
	return [3]float64{float64(x) + 0.5, float64(y) + 0.5, float64(script.Top(g.w, x, y)) + 0.5}
}

func edits(g *Game) int {
	n := 0
	for _, c := range g.w.Chunks() {
		n += len(c.Delta())
	}
	return n
}

func TestWalkOutAndBack(t *testing.T) {
	files := store.Memory{}
	g := open(t, files, "Meadows")
	id := join(t, g, "a")
	start := g.players[0].Z
	g.Step(map[uint8]Input{id: {Pick: spell(t, g, "Fireball"), Aim: aim(g, 14, 14), Cast: true}})
	for range 120 {
		g.Step(nil)
	}
	n := edits(g)
	if n < 200 {
		t.Fatalf("a fireball changed %d voxels", n)
	}
	hole := g.w.Chunk(sim.At{}).Delta()
	for i, dir := range []float64{-1, 1} { // out past the loaded land, and back
		for range 30 * 9 {
			g.Step(map[uint8]Input{id: {Move: [2]float64{dir, 0}, Fly: true, Up: g.players[0].Z < 60}})
			if c := len(g.w.Chunks()); c > 130 {
				t.Fatalf("%d chunks are loaded", c)
			}
		}
		if i == 0 {
			if g.players[0].X > -500 {
				t.Fatalf("got only to x=%.0f", g.players[0].X)
			}
			if g.w.Chunk(sim.At{}) != nil {
				t.Fatal("the start is still loaded")
			}
		}
	}
	got := g.w.Chunk(sim.At{}).Delta()
	if len(got) < len(hole)*9/10 { // fires may have gone out, grass grown
		t.Fatalf("the hole of %d voxels came back with %d", len(hole), len(got))
	}
	if err := g.Save(); err != nil {
		t.Fatal(err)
	}
	total := 0
	for n, b := range files {
		total += len(b)
		t.Logf("%s: %d bytes", n, len(b))
	}
	if total > 20000 {
		t.Errorf("%d bytes for one hole", total)
	}

	// The same world, opened again.
	want := g.w.Chunk(sim.At{}).Delta()
	h := open(t, files, "")
	join(t, h, "a")
	if math.Abs(h.players[0].X-g.players[0].X) > 1e-9 {
		t.Error("the player isn't where they left")
	}
	d, err := h.store.Get(sim.At{})
	if err != nil || len(d) != len(want) {
		t.Fatalf("%d voxels kept of %d, %v", len(d), len(want), err)
	}
	_ = start
}

func TestStandsWalksAndIsPushed(t *testing.T) {
	g := open(t, store.Memory{}, "Proving ground")
	id := join(t, g, "a")
	p := g.players[0]
	for range 30 {
		g.Step(nil)
	}
	if !p.ground || p.Z != 17 {
		t.Fatalf("stands at %v, ground %v", p.Z, p.ground)
	}
	for z := 17; z < 19; z++ { // a step to walk up
		for y := -10; y < 10; y++ {
			g.w.Set(8, y, z, 1)
			g.w.Set(9, y, z, 1)
		}
	}
	for y := -10; y < 10; y++ {
		for z := 17; z < 40; z++ { // and a wall
			g.w.Set(20, y, z, 1)
		}
	}
	for range 60 {
		g.Step(map[uint8]Input{id: {Move: [2]float64{1, 0}}})
	}
	if p.X < 17 || p.X > 19 {
		t.Fatalf("walked to x=%v; the wall is at 20", p.X)
	}
	g.w.Blast(16, 0, 17, 9, g.Engine.Rules.Blast)
	for range 5 {
		g.Step(nil)
	}
	if p.Z < 18 {
		t.Fatalf("a blast at the feet left the player at height %v", p.Z)
	}
}

// Two players in one game, each followed by bytes alone.
func TestMirrorsFollow(t *testing.T) {
	g := open(t, store.Memory{}, "Meadows")
	ids := []uint8{join(t, g, "a"), join(t, g, "b")}
	var fs []*Follower
	var ms []*Mirror
	other := engine(t)
	for _, id := range ids {
		f, hello := g.Follow(id)
		m, err := NewMirror(other, hello)
		if err != nil {
			t.Fatal(err)
		}
		fs, ms = append(fs, f), append(ms, m)
	}
	fire, water, rain, nuke := spell(t, g, "Fireball"), spell(t, g, "Water"), spell(t, g, "Rain"), spell(t, g, "Nuke")
	size, most, steps := 0, 0, 300
	for i := range steps {
		ax, ay := int(g.players[0].X), int(g.players[0].Y)
		in := map[uint8]Input{
			ids[0]: {Pick: fire, Cast: i%40 < 20, Aim: aim(g, ax+16, ay+9)},
			ids[1]: {Pick: water, Cast: i > 200, Aim: aim(g, int(g.players[1].X), int(g.players[1].Y)-9), Move: [2]float64{-1, 0.2}, Fly: true, Up: g.players[1].Z < 62},
		}
		if i == 100 {
			in[ids[0]] = Input{Pick: rain, Cast: true, Aim: aim(g, ax, ay)}
		}
		if i == 160 {
			in[ids[0]] = Input{Pick: nuke, Cast: true, Aim: aim(g, ax+40, ay)}
		}
		for id, x := range in { // through bytes, as from elsewhere
			back, err := ReadInput(AppendInput(nil, x))
			if err != nil {
				t.Fatal(err)
			}
			in[id] = back
		}
		g.Step(in)
		for k, f := range fs {
			b := f.Frame()
			size += len(b)
			if i > 0 {
				most = max(most, len(b))
			}
			if err := ms[k].Apply(b); err != nil {
				t.Fatal(err)
			}
		}
		if i%50 != 49 {
			continue
		}
		for k, m := range ms {
			if len(m.w.Chunks()) < 60 {
				t.Fatalf("mirror %d has %d chunks", k, len(m.w.Chunks()))
			}
			for _, c := range m.w.Chunks() {
				o := g.w.Chunk(c.At)
				for z := range sim.Height {
					for y := range sim.ChunkSize {
						a, b := c.Row(y, z), o.Row(y, z)
						for x := range a {
							if a[x].Mat() != b[x].Mat() {
								t.Fatalf("step %d, mirror %d, chunk %v: voxel %d,%d,%d is %d, should be %d", i, k, c.At, x, y, z, a[x].Mat(), b[x].Mat())
							}
						}
					}
				}
			}
			if len(m.Players()) != 2 || math.Abs(m.Players()[1].X-g.players[1].X) > 0.1 {
				t.Fatalf("mirror %d: players %v", k, m.Players())
			}
		}
	}
	if d := g.players[0].X - g.players[1].X; d < 300 {
		t.Fatalf("the players are only %.0f apart", d)
	}
	t.Logf("%.1f kB a step for each player, %.0f kB at most", float64(size)/float64(steps*2)/1000, float64(most)/1000)

	b := fs[0].Frame()
	for n := range len(b) - 1 { // no cut frame may be taken for a whole one, or crash
		if n < 200 || n%97 == 0 {
			if err := ms[0].Apply(b[:n]); err == nil {
				t.Fatalf("a frame cut to %d bytes was taken", n)
			}
		}
	}
}

func BenchmarkStep(b *testing.B) {
	for name, cast := range map[string]string{"idle": "", "rain": "Rain", "meteors": "Meteors"} {
		b.Run(name, func(b *testing.B) {
			g := open(b, store.Memory{}, "Meadows")
			id := join(b, g, "a")
			for range 90 {
				g.Step(nil)
			}
			i := 0
			for b.Loop() {
				in := Input{}
				if cast != "" && i%300 == 0 {
					in = Input{Cast: true, Pick: spell(b, g, cast), Aim: aim(g, 12, 12)}
				}
				g.Step(map[uint8]Input{id: in})
				i++
			}
		})
	}
}

// Twelve seconds after each spell of the second row.
func BenchmarkGreatSpells(b *testing.B) {
	for i, s := range engine(b).Spells {
		if s.Row == 0 {
			continue
		}
		b.Run(s.Name, func(b *testing.B) {
			var worst, sum time.Duration
			n := 0
			for b.Loop() {
				b.StopTimer()
				g := open(b, store.Memory{}, "Meadows")
				id := join(b, g, "a")
				at := aim(g, 40, 30)
				b.StartTimer()
				for k := range 360 {
					t := time.Now()
					g.Step(map[uint8]Input{id: {Pick: i, Cast: k == 0, Aim: at}})
					d := time.Since(t)
					sum += d
					worst = max(worst, d)
					n++
				}
			}
			b.ReportMetric(sum.Seconds()*1000/float64(n), "ms/step")
			b.ReportMetric(worst.Seconds()*1000, "ms/worst")
		})
	}
}
