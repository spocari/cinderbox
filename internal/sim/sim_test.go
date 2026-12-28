package sim

import (
	"fmt"
	"math"
	"testing"
)

// testRules are a few plain materials, so that these tests don't hang on
// the game's own numbers.
type testMats struct {
	stone, gravel, sand, water, oil, wood, fire, smoke, dirt, powder Mat
}

func testRules(t testing.TB) (*Rules, testMats) {
	t.Helper()
	r := NewRules()
	d := func(n string) Mat {
		m, err := r.Declare(n)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	m := testMats{d("stone"), d("gravel"), d("sand"), d("water"), d("oil"), d("wood"), d("fire"), d("smoke"), d("dirt"), d("powder")}
	r.Define(m.stone, Material{Kind: Solid, Hardness: 25, Reach: 12, Breaks: m.gravel})
	r.Define(m.dirt, Material{Kind: Solid, Hardness: 8, Reach: 3, Breaks: m.sand})
	r.Define(m.gravel, Material{Kind: Powder, Density: 200, Hardness: 6, Fall: 2, Slide: Odds(0.5)})
	r.Define(m.sand, Material{Kind: Powder, Density: 180, Hardness: 4, Fall: 2, Slide: Always})
	r.Define(m.powder, Material{Kind: Powder, Density: 170, Hardness: 4, Fall: 2, Slide: Always})
	r.Define(m.water, Material{Kind: Liquid, Density: 100, Fall: 2, Flow: 5, Wander: 16, Move: Always})
	r.Define(m.oil, Material{Kind: Liquid, Density: 80, Fall: 2, Flow: 3, Wander: 16, Move: Odds(0.7)})
	r.Define(m.wood, Material{Kind: Solid, Hardness: 10, Reach: 20, Breaks: m.gravel})
	r.Define(m.fire, Material{Kind: Gas, Density: 3, Move: Odds(0.4), Decay: Odds(0.08), Into: m.smoke})
	r.Define(m.smoke, Material{Kind: Gas, Density: 2, Move: Odds(0.6), Decay: Odds(0.01)})
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(r.React(m.fire, m.wood, Reaction{Chance: Odds(0.05), A: m.fire, B: m.fire}, false))
	must(r.React(m.fire, m.water, Reaction{Chance: Always, A: Air, B: m.water}, false))
	must(r.React(m.fire, m.powder, Reaction{Chance: Always, A: m.fire, B: m.fire, Blast: 6}, false))
	return r, m
}

// flat is a generator of level ground, with a pillar every so often.
type flat struct {
	high int
	m    Mat
}

func (f flat) Generate(at At, out *[ChunkVoxels]Mat) {
	clear(out[:])
	for y := range ChunkSize {
		for x := range ChunkSize {
			out[Index(x, y, 0)] = Bedrock
			for z := 1; z <= f.high; z++ {
				out[Index(x, y, z)] = f.m
			}
		}
	}
}

// world is n×n chunks around 0, 0, of which those at the rim don't move.
func world(t testing.TB, r *Rules, n, high int, m Mat) *World {
	t.Helper()
	w := New(r, flat{high, m}, 1)
	for y := range n {
		for x := range n {
			w.Load(At{x - n/2, y - n/2}, nil)
		}
	}
	return w
}

func fill(w *World, x0, y0, z0, x1, y1, z1 int, m Mat) {
	for z := z0; z < z1; z++ {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				w.Set(x, y, z, m)
			}
		}
	}
}

// walls are four bedrock walls around a square from -n to n-1.
func walls(w *World, n, z1 int) {
	fill(w, -n-1, -n-1, 1, n+1, -n, z1, Bedrock)
	fill(w, -n-1, n, 1, n+1, n+1, z1, Bedrock)
	fill(w, -n-1, -n, 1, -n, n, z1, Bedrock)
	fill(w, n, -n, 1, n+1, n, z1, Bedrock)
}

func settle(t testing.TB, w *World, most int) int {
	t.Helper()
	for i := range most {
		if w.Asleep() {
			return i
		}
		w.Step()
	}
	t.Fatalf("still awake after %d steps", most)
	return 0
}

// All of these work across (0, 0), where four chunks meet.

func TestSandPilesAndSleeps(t *testing.T) {
	r, m := testRules(t)
	w := world(t, r, 4, 0, Air)
	fill(w, -2, -2, 10, 2, 2, 30, m.sand)
	settle(t, w, 500)
	if n := w.Count(m.sand); n != 4*4*20 {
		t.Fatalf("%d sand left of %d", n, 4*4*20)
	}
	for z := 2; z < Height; z++ {
		for y := -32; y < 32; y++ {
			for x := -32; x < 32; x++ {
				if w.Get(x, y, z).Mat() == m.sand && w.Get(x, y, z-1).Mat() != m.sand {
					t.Fatalf("sand hangs at %d,%d,%d", x, y, z)
				}
			}
		}
	}
	if w.Get(8, 8, 1).Mat() != Air || w.Get(-3, -3, 1).Mat() != m.sand || w.Get(2, 2, 1).Mat() != m.sand {
		t.Fatal("the pile isn't around 0, 0")
	}
}

func TestWaterLevelsAndIsKept(t *testing.T) {
	r, m := testRules(t)
	w := world(t, r, 4, 0, Air)
	walls(w, 16, 20)
	fill(w, -16, -16, 1, -10, 16, 17, m.water) // a dam that isn't there any more
	n := w.Count(m.water)
	settle(t, w, 3000)
	if got := w.Count(m.water); got != n {
		t.Fatalf("%d water, was %d", got, n)
	}
	for z := n/(32*32) + 3; z < Height; z++ { // 3 layers hold it
		for y := -16; y < 16; y++ {
			for x := -16; x < 16; x++ {
				if w.Get(x, y, z).Mat() == m.water {
					t.Fatalf("water stands at height %d", z)
				}
			}
		}
	}
}

func TestOilFloats(t *testing.T) {
	r, m := testRules(t)
	w := world(t, r, 4, 0, Air)
	walls(w, 8, 10)
	fill(w, -8, -8, 1, 8, 8, 3, m.oil)
	fill(w, -8, -8, 3, 8, 8, 5, m.water)
	settle(t, w, 2000)
	for y := -8; y < 8; y++ {
		for x := -8; x < 8; x++ {
			if w.Get(x, y, 1).Mat() != m.water || w.Get(x, y, 4).Mat() != m.oil {
				t.Fatalf("at %d,%d: %v below, %v on top", x, y, w.Get(x, y, 1).Mat(), w.Get(x, y, 4).Mat())
			}
		}
	}
}

func TestLedgesHoldOnlySoFar(t *testing.T) {
	r, m := testRules(t)
	w := world(t, r, 4, 0, Air)
	fill(w, -20, -8, 1, -4, 8, 10, m.stone)
	fill(w, -4, -8, 9, 30, 8, 10, m.stone)
	settle(t, w, 2000)
	if w.Get(-4+8, 0, 9).Mat() != m.stone {
		t.Error("a ledge of 8 fell; stone reaches 12")
	}
	if w.Get(-4+16, 0, 9).Mat() == m.stone {
		t.Error("a ledge of 16 holds; stone reaches 12")
	}
}

func TestCutOffPieceFalls(t *testing.T) {
	r, m := testRules(t)
	w := world(t, r, 4, 0, Air)
	fill(w, -1, -1, 1, 1, 1, 10, m.wood)
	fill(w, -6, -6, 10, 6, 6, 14, m.wood)
	settle(t, w, 1000)
	if w.Get(5, 5, 12).Mat() != m.wood {
		t.Fatal("the top fell while the post stood")
	}
	fill(w, -1, -1, 4, 1, 1, 5, Air)
	settle(t, w, 1000)
	if n := w.Count(m.wood); n != 2*2*3 {
		t.Fatalf("%d wood stands, want the stump's 12", n)
	}
}

func TestBlast(t *testing.T) {
	r, m := testRules(t)
	hole := func(mat Mat) int {
		w := world(t, r, 4, 24, mat)
		n := w.Count(mat)
		w.Blast(0, 0, 24, 10, Shape{})
		return n - w.Count(mat)
	}
	soft, hard := hole(m.dirt), hole(m.stone)
	if hard < 30 || soft < 2*hard {
		t.Fatalf("a blast took %d dirt and %d stone", soft, hard)
	}
	// Bedrock shields.
	w := world(t, r, 4, 0, Air)
	fill(w, 2, -32, 1, 3, 32, 48, Bedrock)
	fill(w, 3, -32, 1, 16, 32, 48, m.dirt)
	n := w.Count(m.dirt)
	w.Blast(-4, 0, 24, 12, Shape{})
	if w.Count(m.dirt) != n {
		t.Fatal("a blast went through bedrock")
	}
}

func TestBlastKeepsWater(t *testing.T) {
	r, m := testRules(t)
	w := world(t, r, 4, 0, Air)
	walls(w, 20, 60)
	fill(w, -20, -20, 1, 20, 20, 7, m.water)
	n := w.Count(m.water)
	w.Blast(0, 0, 6, 8, Shape{Throw: Odds(0.3)})
	settle(t, w, 3000)
	if got := w.Count(m.water); got != n {
		t.Fatalf("%d water, was %d", got, n)
	}
}

// A trail of powder goes off to its end, though now and then a blast blows a
// gap into it that the fire can't cross.
func TestPowderChain(t *testing.T) {
	whole := 0
	for seed := range uint64(12) {
		r, m := testRules(t)
		r.Blast = Shape{Throw: Odds(0.2), Fill: m.fire, FillP: Odds(0.3)}
		w := world(t, r, 4, 8, m.stone)
		w.Seed = seed
		fill(w, -28, -1, 9, 28, 1, 11, m.powder)
		fill(w, -28, -2, 9, -24, 2, 12, m.fire)
		for range 400 {
			w.Step()
		}
		if w.Count(m.powder) <= 40 {
			whole++
		}
	}
	if whole < 6 {
		t.Fatalf("%d of 12 trails went off", whole)
	}
}

// A great blast grows over some steps, makes a round hole and is the same
// each time.
func TestGreatBlast(t *testing.T) {
	r, m := testRules(t)
	run := func() *World {
		w := world(t, r, 8, 40, m.dirt)
		w.Blast(0, 0, 40, 60, Shape{Force: 256, Fill: m.fire, FillP: Odds(0.02), Throw: Odds(0.02), Boil: Always})
		steps := 0
		for ; len(w.fronts) > 0; steps++ {
			w.Step()
		}
		if steps < 15 || steps > 60 {
			t.Fatalf("it took %d steps", steps)
		}
		return w
	}
	w := run()
	if w.Hash() != run().Hash() {
		t.Fatal("two runs differ")
	}
	// How far it went along the axes and slantwise, in a layer below.
	reach := func(dx, dy int) float64 {
		k := 0
		for w.Get(k*dx, k*dy, 32).Mat() != m.dirt && k < 90 {
			k++
		}
		return float64(k) * math.Hypot(float64(dx), float64(dy))
	}
	straight, slant := reach(1, 0), reach(1, 1)
	if straight < 35 || slant < 35 || math.Abs(straight-slant) > 8 {
		t.Fatalf("the hole reaches %.0f straight and %.0f slantwise", straight, slant)
	}
	for range 20 { // more than can be under way must do no harm
		w.Blast(0, 0, 63, MaxBlast+9, Shape{Boil: Always})
	}
	for range 200 {
		w.Step()
	}
	if len(w.fronts) != 0 {
		t.Fatal("blasts are left")
	}
}

// messy is a bit of everything, moving, in n×n chunks.
func messy(t testing.TB, n int) (*World, testMats) {
	r, m := testRules(t)
	w := world(t, r, n, 20, m.stone)
	h := (n - 2) * ChunkSize / 2
	fill(w, -h/2, -h/2, 21, 0, 0, 56, m.wood)
	fill(w, 0, -h/2, 21, h/2, 0, 56, m.water)
	fill(w, -h/2, 0, 21, 0, h/2, 56, m.sand)
	fill(w, -h/2, -h/2, 56, 0, -h/2+3, 58, m.fire)
	return w, m
}

func TestSameSeedSameWorld(t *testing.T) {
	run := func(backwards bool) uint64 {
		w, _ := messy(t, 5)
		if backwards { // loading order must not matter
			w2 := New(w.Rules, w.gen, w.Seed)
			for i := range w.order {
				c := w.order[len(w.order)-1-i]
				w2.Load(c.At, c.Delta())
			}
			w = w2
		} else {
			w2 := New(w.Rules, w.gen, w.Seed)
			for _, c := range w.order {
				w2.Load(c.At, c.Delta())
			}
			w = w2
		}
		for i := range 150 {
			if i%40 == 20 {
				w.Blast(i/10-10, 4, 24, 9, Shape{Throw: Odds(0.4)})
			}
			w.Step()
		}
		return w.Hash()
	}
	if a, b := run(false), run(true); a != b {
		t.Fatalf("%x and %x", a, b)
	}
}

func TestDeltaIsOnlyWhatChanged(t *testing.T) {
	r, m := testRules(t)
	w := world(t, r, 3, 10, m.stone)
	for range 40 {
		w.Step()
	}
	for _, c := range w.Chunks() {
		if d := c.Delta(); len(d) != 0 {
			t.Fatalf("untouched chunk %v has a delta of %d", c.At, len(d))
		}
	}
	w.Set(-1, -1, 11, m.wood)
	w.Set(-1, -1, 10, Air)
	w.Set(5, 5, 10, Air)
	w.Set(5, 5, 10, m.stone) // back as it was
	want := Delta{{uint16(Index(31, 31, 10)), Air}, {uint16(Index(31, 31, 11)), m.wood}}
	if d := w.Chunk(At{-1, -1}).Delta(); len(d) != 2 || d[0] != want[0] || d[1] != want[1] {
		t.Fatalf("delta %v, want %v", d, want)
	}
	if d := w.Chunk(At{0, 0}).Delta(); len(d) != 0 {
		t.Fatalf("a change taken back is in the delta: %v", d)
	}
}

func TestUnloadAndLoadAgain(t *testing.T) {
	w, _ := messy(t, 5)
	for range 60 {
		w.Step()
	}
	w.debris = nil
	want := w.MatHash()
	kept := map[At]Delta{}
	var all []At
	for _, c := range w.Chunks() {
		all = append(all, c.At)
	}
	size, voxels := 0, 0
	for _, at := range all {
		d := w.Unload(at)
		b := AppendDelta(nil, d)
		size += len(b)
		voxels += len(d)
		back, rest, err := ReadDelta(b)
		if err != nil || len(rest) != 0 {
			t.Fatal(err, len(rest))
		}
		kept[at] = back
	}
	if len(w.Chunks()) != 0 {
		t.Fatal("chunks are left")
	}
	for _, at := range all {
		w.Load(at, kept[at])
	}
	if got := w.MatHash(); got != want {
		t.Fatal("the world came back different")
	}
	t.Logf("%d changed voxels in %d bytes", voxels, size)
}

// A copy that never steps, fed only with Changes, is what another player's
// machine has.
func TestReplicaFollows(t *testing.T) {
	w, m := messy(t, 5)
	r2 := New(w.Rules, w.gen, w.Seed)
	for _, c := range w.Chunks() {
		r2.Load(c.At, c.Delta())
		c.Changes(nil)
	}
	bytes := 0
	for i := range 200 {
		if i == 50 {
			w.Blast(3, 3, 22, 12, Shape{Throw: Odds(0.4), Fill: m.fire, FillP: Odds(0.2)})
		}
		w.Step()
		for _, c := range w.Chunks() {
			d := c.Changes(nil)
			b := AppendDelta(nil, d)
			bytes += len(b)
			got, _, err := ReadDelta(b)
			if err != nil {
				t.Fatal(err)
			}
			r2.Apply(c.At, got)
		}
		if i%50 == 49 && w.MatHash() != r2.MatHash() {
			t.Fatalf("the copy differs after step %d", i)
		}
	}
	t.Logf("%.1f kB a step", float64(bytes)/200/1000)
}

func TestReadDeltaRefusesNonsense(t *testing.T) {
	for _, b := range [][]byte{nil, {1}, {1, 0}, {1, 0, 0, 5}, {1, 0xff, 0xff, 0xff, 1, 1, 1}, {2, 0, 1, 1}} {
		if _, _, err := ReadDelta(b); err == nil {
			t.Errorf("%v was read", b)
		}
	}
}

func BenchmarkStep(b *testing.B) {
	for _, n := range []int{5, 7, 9} { // 3, 5 and 7 chunks a side alive
		b.Run(fmt.Sprintf("allawake/%d", n-2), func(b *testing.B) {
			w, _ := messy(b, n)
			seen := 0
			for b.Loop() {
				w.WakeAll()
				w.Step()
				seen += w.Stepped
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(seen), "ns/voxel")
		})
		b.Run(fmt.Sprintf("flood/%d", n-2), func(b *testing.B) {
			steps := 0
			for b.Loop() {
				b.StopTimer()
				w, _ := messy(b, n)
				b.StartTimer()
				for range 60 {
					w.Step()
				}
				steps += 60
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(steps)/1e6, "ms/step")
		})
	}
}

func BenchmarkBlast(b *testing.B) {
	r, m := testRules(b)
	w := world(b, r, 5, 0, Air)
	for b.Loop() {
		b.StopTimer()
		fill(w, -30, -30, 1, 30, 30, 32, m.dirt)
		b.StartTimer()
		w.Blast(0, 0, 30, 12, Shape{Throw: Odds(0.35)})
	}
}

func BenchmarkLoad(b *testing.B) {
	r, m := testRules(b)
	w := New(r, flat{20, m.stone}, 1)
	for b.Loop() {
		w.Load(At{0, 0}, nil)
		w.Unload(At{0, 0})
	}
}
