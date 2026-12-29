package sim

import "testing"

// gripRules are testRules whose wood and stone hold together.
func gripRules(t testing.TB) (*Rules, testMats) {
	r, m := testRules(t)
	r.Materials[m.wood].Grip, r.Materials[m.stone].Grip = 400, 30
	return r, m
}

// tower is a hollow tower of stone on dirt, 13 wide and 30 high.
func tower(t testing.TB) (*World, testMats) {
	r, m := gripRules(t)
	w := world(t, r, 6, 10, m.dirt)
	fill(w, -6, -6, 11, 7, 7, 41, m.stone)
	fill(w, -5, -5, 11, 6, 6, 41, Air)
	settle(t, w, 1000)
	return w, m
}

// drops steps a world until all lies still and gives the most bodies there
// were at once.
func drops(t testing.TB, w *World) int {
	t.Helper()
	most := 0
	for range 3000 {
		w.Step()
		most = max(most, len(w.bodies))
		if w.Asleep() {
			return most
		}
	}
	t.Fatalf("still moving after 3000 steps, %d bodies", len(w.bodies))
	return 0
}

func highest(w *World, m Mat) int {
	for z := Height - 1; z > 0; z-- {
		for y := -60; y < 60; y++ {
			for x := -60; x < 60; x++ {
				if w.Get(x, y, z).Mat() == m {
					return z
				}
			}
		}
	}
	return 0
}

func TestTowerOutOfBalanceTopples(t *testing.T) {
	w, m := tower(t)
	n := w.Count(m.stone) + w.Count(m.gravel)
	fill(w, -6, -7, 14, 4, 8, 17, Air) // all but one wall
	cut := n - w.Count(m.stone)
	if drops(t, w) == 0 {
		t.Fatal("it stands on one wall")
	}
	if h := highest(w, m.stone); h > 30 {
		t.Errorf("it still stands %d high", h)
	}
	got, want := w.Count(m.stone)+w.Count(m.gravel), n-cut
	if got < want*94/100 || got > want*106/100 {
		t.Errorf("%d voxels came down of %d", got, want)
	}
	if s := w.Count(m.stone); s < want/2 {
		t.Errorf("only %d of %d are still stone: it crumbled", s, want)
	}
}

func TestSmallDamageIsBorne(t *testing.T) {
	w, _ := tower(t)
	fill(w, -6, -3, 14, -4, 3, 19, Air) // a gate
	if n := drops(t, w); n != 0 {
		t.Fatal("a gate brought the tower down")
	}
}

func TestNotchedTrunkHoldsUntilThin(t *testing.T) {
	r, m := gripRules(t)
	w := world(t, r, 6, 10, m.dirt)
	fill(w, -2, -2, 11, 2, 2, 30, m.wood)
	fill(w, -5, -5, 25, 5, 5, 31, m.wood)
	settle(t, w, 1000)
	fill(w, -2, -2, 14, 0, 2, 16, Air)
	if drops(t, w) != 0 {
		t.Fatal("half a trunk didn't hold")
	}
	fill(w, -2, -2, 14, 2, 1, 16, Air)
	fill(w, -2, -2, 14, 1, 2, 16, Air)
	if drops(t, w) == 0 {
		t.Fatal("a splinter held a tree")
	}
}

func TestCutThroughFallsWhole(t *testing.T) {
	w, m := tower(t)
	n := w.Count(m.stone)
	fill(w, -6, -6, 14, 7, 7, 15, Air)
	w.Step()
	w.Step()
	if len(w.bodies) != 1 || w.Count(m.stone) != n-48 {
		t.Fatalf("%d bodies, %d stone of %d", len(w.bodies), w.Count(m.stone), n-48)
	}
	drops(t, w)
}

// Loading order must not matter for what falls either.
func TestFallsTheSameEveryTime(t *testing.T) {
	run := func(backwards bool) (h uint64, most int) {
		w, _ := tower(t)
		w2 := New(w.Rules, w.gen, w.Seed)
		for i := range w.order {
			if backwards {
				i = len(w.order) - 1 - i
			}
			w2.Load(w.order[i].At, w.order[i].Delta())
		}
		fill(w2, -6, -7, 14, 4, 8, 17, Air)
		h = 1
		for range 250 {
			w2.Step()
			most = max(most, len(w2.bodies))
			h = h*31 + w2.Hash()
		}
		return h, most
	}
	a, n := run(false)
	b, _ := run(true)
	if a != b || n == 0 {
		t.Fatalf("%x and %x, %d bodies", a, b, n)
	}
	// Whole numbers give this on every machine. It changes with the rules of
	// falling, and only with them.
	t.Logf("%x", a)
}

func TestLandedLeavesNoTrace(t *testing.T) {
	w, m := tower(t)
	fill(w, -6, -7, 14, 4, 8, 17, Air)
	for len(w.bodies) == 0 || w.bodies[0].age < 25 {
		w.Step()
	}
	flying := len(w.bodies[0].parts)
	still := func() int { return w.Count(m.stone) + w.Count(m.gravel) }
	before, all := w.Hash(), still()
	kept := map[At]Delta{}
	w.Landed(func() {
		if n := still() - flying; n < all*94/100 { // Count has the body, too
			t.Errorf("%d kept of %d", n, all)
		}
		for _, c := range w.Chunks() {
			kept[c.At] = c.Delta()
		}
	})
	if w.Hash() != before {
		t.Fatal("keeping it changed the world")
	}
	w2 := New(w.Rules, w.gen, w.Seed)
	for _, c := range w.Chunks() {
		w2.Load(c.At, kept[c.At])
	}
	if n := w2.Count(m.stone) + w2.Count(m.gravel); n < all*94/100 {
		t.Errorf("%d came back of %d", n, all)
	}
	drops(t, w2)
}

func TestUnloadPutsDown(t *testing.T) {
	w, m := tower(t)
	n := w.Count(m.stone)
	fill(w, -6, -6, 14, 7, 7, 15, Air)
	w.Step()
	w.Step()
	d := w.Unload(At{0, 0})
	if len(w.bodies) != 0 {
		t.Fatal("a body is left in a chunk that isn't there")
	}
	w.Load(At{0, 0}, d)
	if got := w.Count(m.stone); got < (n-48)*94/100 {
		t.Fatalf("%d stone of %d", got, n-48)
	}
}

// Water is never lost, whatever falls into it.
func TestFallsIntoWater(t *testing.T) {
	r, m := gripRules(t)
	w := world(t, r, 6, 0, Air)
	walls(w, 30, 40)
	fill(w, -30, -30, 1, 30, 30, 5, m.water)
	fill(w, -4, -4, 20, 4, 4, 30, m.wood)
	n := w.Count(m.water)
	if drops(t, w) == 0 {
		t.Fatal("it crumbled")
	}
	if got := w.Count(m.water); got != n {
		t.Fatalf("%d water, was %d", got, n)
	}
}

func BenchmarkTopple(b *testing.B) {
	steps, bodies := 0, 0
	for b.Loop() {
		b.StopTimer()
		w, _ := tower(b)
		fill(w, -6, -7, 14, 4, 8, 17, Air)
		b.StartTimer()
		for range 150 {
			w.Step()
			steps++
			bodies += len(w.bodies)
		}
	}
	b.ReportMetric(float64(b.Elapsed().Microseconds())/float64(steps), "µs/step")
	b.ReportMetric(float64(bodies)/float64(steps), "bodies")
}
