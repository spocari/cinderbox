package script

import (
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"cinderbox/internal/gen"
	"cinderbox/internal/sim"
	"cinderbox/rules"
)

func load(t testing.TB) *Engine {
	t.Helper()
	e, err := Load(rules.FS, func(s string) { t.Error(s) })
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// around loads n×n chunks about 0, 0.
func around(w *sim.World, n int) {
	for y := range n {
		for x := range n {
			w.Load(sim.At{X: x - n/2, Y: y - n/2}, nil)
		}
	}
}

// Land that moved by itself would give every chunk a delta.
func TestGeneratedLandIsStill(t *testing.T) {
	e := load(t)
	for i := range e.Worlds {
		for _, seed := range []uint32{1, 2, 77} {
			w := sim.New(e.Rules, &gen.World{Spec: &e.Worlds[i].Spec, Seed: seed}, uint64(seed))
			w.RandomTicks = 0 // grass may grow
			around(w, 11)
			steps := 0
			for steps < 200 && !w.Asleep() {
				w.Step()
				steps++
			}
			n, chunks := 0, 0
			what := map[string]int{}
			for _, c := range w.Chunks() {
				d := c.Delta()
				n += len(d)
				if len(d) > 0 {
					chunks++
					base := make([]sim.Mat, sim.ChunkVoxels)
					(&gen.World{Spec: &e.Worlds[i].Spec, Seed: seed}).Generate(c.At, (*[sim.ChunkVoxels]sim.Mat)(base))
					for _, x := range d {
						what[e.Rules.Materials[base[x.I]].Name+" -> "+e.Rules.Materials[x.M].Name]++
					}
				}
			}
			// A lump of rock afloat in an oil pocket may still drop.
			if n > 10 || steps == 200 {
				t.Errorf("%s, seed %d: %d voxels in %d chunks moved, asleep after %d steps: %v", e.Worlds[i].Name, seed, n, chunks, steps, what)
			}
		}
	}
}

// Each region lies still, too, wherever it is.
func TestRegionsAreStill(t *testing.T) {
	e := load(t)
	for i := range e.Worlds {
		spec := &e.Worlds[i].Spec
		for r := range spec.Regions.Kinds {
			t.Run(spec.Regions.Kinds[r].Name, func(t *testing.T) {
				t.Parallel()
				for seed := uint32(1); seed <= 3; seed++ {
					g := &gen.World{Spec: spec, Seed: seed}
					at, ok := sim.At{}, false
					for k := 0; k < 100*100 && !ok; k++ {
						x, y := (k%100-50)*64, (k/100-50)*64
						ok = true
						for _, d := range [][2]int{{0, 0}, {100, 0}, {-100, 0}, {0, 100}, {0, -100}} {
							ok = ok && g.RegionAt(x+d[0], y+d[1]) == r
						}
						at = sim.ChunkOf(x, y)
					}
					if !ok {
						t.Fatalf("seed %d has none", seed)
					}
					w := sim.New(e.Rules, g, uint64(seed))
					w.RandomTicks = 0
					for y := -5; y <= 5; y++ {
						for x := -5; x <= 5; x++ {
							w.Load(sim.At{X: at.X + x, Y: at.Y + y}, nil)
						}
					}
					steps, n := 0, 0
					for ; steps < 200 && !w.Asleep(); steps++ {
						w.Step()
					}
					for _, c := range w.Chunks() {
						n += len(c.Delta())
					}
					if n > 10 || steps == 200 || w.Bodies() > 0 {
						t.Errorf("seed %d, chunk %v: %d voxels moved, asleep after %d steps", seed, at, n, steps)
					}
				}
			})
		}
	}
}

// Every kind of town comes up, and none of it moves by itself.
func TestTownsAreStill(t *testing.T) {
	e := load(t)
	for i := range e.Worlds {
		spec := &e.Worlds[i].Spec
		if len(spec.Towns.Kinds) == 0 {
			continue
		}
		g := &gen.World{Spec: spec, Seed: 4}
		seen := map[string]bool{}
		for k := 0; k < 400*400 && len(seen) < len(spec.Towns.Kinds); k++ {
			s := g.TownAt((k%400-200)*40, (k/400-200)*40)
			if s == nil || seen[s.Name] {
				continue
			}
			seen[s.Name] = true
			w := sim.New(e.Rules, g, 1)
			w.RandomTicks = 0
			r := s.Radius/sim.ChunkSize + 3
			mid := sim.ChunkOf(s.X, s.Y)
			for y := -r; y <= r; y++ {
				for x := -r; x <= r; x++ {
					w.Load(sim.At{X: mid.X + x, Y: mid.Y + y}, nil)
				}
			}
			steps := 0
			for ; steps < 200 && !w.Asleep(); steps++ {
				w.Step()
			}
			what := map[string]int{}
			for _, c := range w.Chunks() {
				base := make([]sim.Mat, sim.ChunkVoxels)
				if d := c.Delta(); len(d) > 0 {
					g.Generate(c.At, (*[sim.ChunkVoxels]sim.Mat)(base))
					for _, x := range d {
						if int(x.I)/(sim.ChunkSize*sim.ChunkSize) >= s.High-4 { // below are caves
							what[e.Rules.Materials[base[x.I]].Name+" -> "+e.Rules.Materials[x.M].Name]++
						}
					}
				}
			}
			if len(what) > 0 || steps == 200 || w.Bodies() > 0 {
				t.Errorf("%s at %d, %d, asleep after %d steps: %v", s.Name, s.X, s.Y, steps, what)
			}
		}
		if len(seen) < len(spec.Towns.Kinds) {
			t.Errorf("%s has only %v", e.Worlds[i].Name, seen)
		}
	}
}

func TestSpellsCast(t *testing.T) {
	e := load(t)
	h := &fakeHost{w: sim.New(e.Rules, &gen.World{Spec: &e.Worlds[0].Spec, Seed: 1}, 1)}
	around(h.w, 5)
	e.Attach(h)
	for i, s := range e.Spells {
		if len(s.Icon) != 12 {
			t.Errorf("%s: icon has %d rows", s.Name, len(s.Icon))
		}
		for _, r := range s.Icon {
			if len(r) != 12 {
				t.Errorf("%s: icon row %q isn't 12 wide", s.Name, r)
			}
			for _, c := range r {
				if c != '.' && s.Colors[string(c)] == "" {
					t.Errorf("%s: icon has %q without a colour", s.Name, c)
				}
			}
		}
		before := h.w.Hash() + uint64(len(h.shots))
		to := [3]float64{3, 3, float64(Top(h.w, 3, 3))}
		e.Cast(i, to, [3]float64{0, 0, 30}, true)
		for range 10 {
			h.w.Step()
			h.ticks++
			e.Tick()
		}
		for _, s := range h.shots {
			e.Fly(s.ID, 1, 1, 30)
			e.Hit(s.ID, 3, 3, 24)
		}
		h.shots = nil
		if h.w.Hash() == before {
			t.Errorf("%s did nothing", s.Name)
		}
	}
	for range 1200 { // the longest spell takes half a minute
		h.ticks++
		e.Tick()
	}
	if e.timers != 0 {
		t.Errorf("%d timers are left", e.timers)
	}
}

type fakeHost struct {
	w     *sim.World
	ticks int
	shots []Shot
}

func (h *fakeHost) Sim() *sim.World                       { return h.w }
func (h *fakeHost) Time() float64                         { return float64(h.ticks) / StepsPerSecond }
func (h *fakeHost) Shoot(s Shot)                          { h.shots = append(h.shots, s) }
func (h *fakeHost) Push(x, y, z, r, speed float64)        {}
func (h *fakeHost) Sound(name string, x, y, z, v float64) {}
func (h *fakeHost) Flash(x, y, z, r float64, c uint32)    {}
func (h *fakeHost) Shake(x, y, z, r float64)              {}
func (h *fakeHost) Say(string)                            {}

func TestMistakesAreNamed(t *testing.T) {
	for src, want := range map[string]string{
		`material("a", {kind: "solid"})`:                                                      "reach",
		`material("a", {kind: "powder", colors: ["#123456"], densty: 4})`:                     "densty",
		`material("a", {kind: "powder", colors: ["#123456"]}); react("a", "b", {chance: 1})`:  `"b"`,
		`material("a", {kind: "powder", colors: ["#123456"]}); react("a", "#x", {chance: 1})`: "#x",
		`material("a", {kind: "jelly", colors: ["#123456"]})`:                                 "jelly",
		`spell({name: "x"})`:                    "cast",
		`world({name: "w", layers: [["mud"]]})`: "mud",
		`let x = ;`:                             "1.js",
		`material("a", {kind: "powder", colors: ["#123456"]}); thing("t", {build() {}});
world({name: "w", regions: {apart: 300, blend: 40, kinds: [{name: "r", layers: [["a"]]}]}, things: [{thing: "t", every: 9, on: ["a"], in: ["q"]}]})`: `"q"`,
		`spell({name: "s", cast() {}}); quest({start: ["s"], towers: [{spell: "t"}], tower: 1, town: 1})`: `"t"`,
		`spell({name: "s", cast() {}}); quest({start: ["s"], towers: [{spell: "s"}], tower: 1, town: 1})`: "twice",
		`material("a", {kind: "powder", colors: ["#123456"]});
world({name: "w", layers: [["a"]], towns: {every: 200, chance: 1, skirt: 9, kinds: ["x"]}})`: `"x"`,
	} {
		_, err := Load(fstest.MapFS{"1.js": {Data: []byte(src)}}, func(string) {})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %v doesn't name %s", src, err, want)
		}
	}
}

func BenchmarkLoad(b *testing.B) {
	for b.Loop() {
		load(b)
	}
}

func BenchmarkGenerate(b *testing.B) {
	e := load(b)
	var out [sim.ChunkVoxels]sim.Mat
	for i := range e.Worlds {
		b.Run(e.Worlds[i].Name, func(b *testing.B) {
			g := &gen.World{Spec: &e.Worlds[i].Spec, Seed: 5}
			n := 0
			for b.Loop() {
				g.Generate(sim.At{X: n % 50, Y: n / 50}, &out)
				n++
			}
		})
	}
}

// What it would cost to ask a script about every voxel.
func BenchmarkScriptCall(b *testing.B) {
	e := load(b)
	for b.Loop() {
		e.Fly(0, 1, 2, 3)
	}
}

func TestEndlessScriptIsStopped(t *testing.T) {
	src := `material("a", {kind: "powder", colors: ["#123456"]});
spell({name: "loop", cast() { for (;;); }});
world({name: "w", base: 5, layers: [["a"]]});`
	said := 0
	e, err := Load(fstest.MapFS{"1.js": {Data: []byte(src)}}, func(string) { said++ })
	if err != nil {
		t.Fatal(err)
	}
	h := &fakeHost{w: sim.New(e.Rules, &gen.World{Spec: &e.Worlds[0].Spec, Seed: 1}, 1)}
	e.Attach(h)
	was := CallLimit
	CallLimit = 100 * time.Millisecond
	defer func() { CallLimit = was }()
	e.Cast(0, [3]float64{}, [3]float64{}, true)
	if !e.Dead() || said == 0 {
		t.Fatal("it wasn't stopped, or nobody was told")
	}
	e.Cast(0, [3]float64{}, [3]float64{}, true) // must do nothing
	e.Tick()
	e.Attach(h)
}
