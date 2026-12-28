package store

import (
	"slices"
	"testing"

	"cinderbox/internal/sim"
)

func rules(t *testing.T, names ...string) *sim.Rules {
	r := sim.NewRules()
	for _, n := range names {
		id, err := r.Declare(n)
		if err != nil {
			t.Fatal(err)
		}
		r.Define(id, sim.Material{Kind: sim.Powder})
	}
	return r
}

func TestKeepsDeltasByRegion(t *testing.T) {
	files := Memory{}
	r := rules(t, "sand", "mud")
	sand, _ := r.Lookup("sand")
	mud, _ := r.Lookup("mud")
	s := New(files, r)
	want := map[sim.At]sim.Delta{
		{X: 0, Y: 0}:    {{I: 5000, M: sand}, {I: 5001, M: sand}, {I: 9000, M: sim.Air}},
		{X: -1, Y: -1}:  {{I: 2000, M: mud}},
		{X: -17, Y: 40}: {{I: 65535, M: mud}},
	}
	for at, d := range want {
		if err := s.Put(at, d); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Flush(nil); err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 || files["r.0.0.cbx"] == nil || files["r.-1.-1.cbx"] == nil || files["r.-2.2.cbx"] == nil {
		t.Fatalf("%d files", len(files))
	}

	// The rules have changed since: other numbers, and no mud.
	r2 := rules(t, "clay", "sand")
	sand2, _ := r2.Lookup("sand")
	s = New(files, r2)
	d, err := s.Get(sim.At{})
	if err != nil || !slices.Equal(d, sim.Delta{{I: 5000, M: sand2}, {I: 5001, M: sand2}, {I: 9000, M: sim.Air}}) {
		t.Fatal(d, err)
	}
	if d, err := s.Get(sim.At{X: -1, Y: -1}); err != nil || len(d) != 0 {
		t.Fatal(d, err)
	}
	if d, err := s.Get(sim.At{X: 3, Y: 3}); err != nil || d != nil {
		t.Fatal(d, err)
	}
}

func TestBrokenFileIsLeftAlone(t *testing.T) {
	files := Memory{"r.0.0.cbx": []byte("CBX1 but no")}
	s := New(files, rules(t, "sand"))
	if _, err := s.Get(sim.At{}); err == nil {
		t.Fatal("a broken file was read")
	}
	if err := s.Put(sim.At{}, sim.Delta{{I: 5000}}); err == nil {
		t.Fatal("a broken file would be written over")
	}
	_ = s.Flush(nil)
	if string(files["r.0.0.cbx"]) != "CBX1 but no" {
		t.Fatal("a broken file was written over")
	}
}
