package sim

import "testing"

// What is near a hole ends in it, the bedrock stays, and the same calls give
// the same world.
func TestSwallow(t *testing.T) {
	r, m := testRules(t)
	run := func() (*World, int) {
		w := world(t, r, 6, 20, m.stone)
		took := 0
		for range 120 {
			took += w.Swallow(0, 0, 30, 5, 24, 400)
			w.Step()
		}
		return w, took
	}
	w, took := run()
	if took < 5000 {
		t.Fatalf("only %d voxels came loose", took)
	}
	for _, d := range w.Flying() {
		x, y, z := int(d.X>>16), int(d.Y>>16), int(d.Z>>16)-30
		if x*x+y*y+z*z < 2*2 { // it goes 2.5 a step after it was looked at
			t.Fatalf("a voxel is still at %d, %d, %d from the middle", x, y, z)
		}
	}
	if w.Get(0, 0, 0).Mat() != Bedrock {
		t.Error("the bedrock is gone")
	}
	if g := w.Get(40, 0, 15).Mat(); g != m.stone {
		t.Error("it reached further than it should")
	}
	if v, _ := run(); v.Hash() != w.Hash() {
		t.Error("twice the same gave two worlds")
	}
}
