package gen

import (
	"math"
	"testing"

	"cinderbox/internal/sim"
)

const (
	tSand sim.Mat = 20 + iota
	tSnow
	tPalm
)

func regionSpec() *Spec {
	s := townSpec()
	hut := box(9, 9, 12, tHouse, false)
	palm := box(1, 1, 9, tPalm, false)
	low := s.Hills
	s.Base, s.Hills, s.Layers = 0, nil, nil
	s.Regions = Regions{Apart: 400, Blend: 70, Kinds: []Region{
		{Name: "green", Share: 1, Base: 20, Hills: low, Layers: []Layer{{Mat: tGrass, Thick: 60}}},
		{Name: "sand", Share: 1, Base: 22, Hills: low, Layers: []Layer{{Mat: tSand, Thick: 60}}},
		{Name: "high", Share: 1, Base: 40, Hills: low, Layers: []Layer{{Mat: tGrass, Thick: 60}}, Peaks: []Peak{{tSnow, 38}}},
	}}
	s.Things = []Things{{Name: "palm", Stamps: palm.Stamps, Every: 9, Chance: 1, On: [sim.MaxMaterials]bool{tSand: true, tGrass: true}, Soft: true, In: 1 << 1}}
	s.Towns.Kinds = append(s.Towns.Kinds, Town{Name: "camp", Share: 1, In: 1 << 1, Radius: 40, Ways: 1, Street: Street{Mat: tRoad, Wide: 5}, Houses: []House{{Piece: hut, Share: 1, To: 1}}})
	s.Towns.Kinds[0].In = 1 << 0
	return s
}

// All regions come up, borders have no cliffs, and each region has its own
// ground, things and towns.
func TestRegions(t *testing.T) {
	g := &World{Spec: regionSpec(), Seed: 6}
	seen := map[int]int{}
	for y := -2500; y < 2500; y += 250 {
		was := g.Top(-2500, y)
		for x := -2499; x < 2500; x++ {
			top := g.Top(x, y)
			if max(top-was, was-top) > 3 {
				t.Fatalf("a step from %d to %d at %d, %d", was, top, x, y)
			}
			was = top
			seen[g.RegionAt(x, y)]++
		}
	}
	for i, r := range g.Spec.Regions.Kinds {
		if seen[i] < 5000 { // of 100,000
			t.Errorf("%s is hardly anywhere: %v", r.Name, seen)
		}
	}
	names := map[string]int{}
	for y := -8; y < 8; y++ {
		for x := -8; x < 8; x++ {
			s := g.place(x, y)
			if s == nil {
				continue
			}
			names[s.Name]++
			if r := g.RegionAt(s.X, s.Y); !s.In.Has(r) {
				t.Errorf("a %s in region %d", s.Name, r)
			}
		}
	}
	if len(names) != 2 {
		t.Errorf("towns are %v", names)
	}
	var out [sim.ChunkVoxels]sim.Mat
	palms := 0
	for i := range 40 * 40 {
		at := sim.At{X: i%40 - 20, Y: i/40 - 20}
		g.Generate(at, &out)
		for k, m := range out {
			x, y, z := at.X*sim.ChunkSize+k%sim.ChunkSize, at.Y*sim.ChunkSize+k/sim.ChunkSize%sim.ChunkSize, k/sim.ChunkSize/sim.ChunkSize
			switch m {
			case tPalm:
				palms++
				if g.RegionAt(x, y) != 1 {
					t.Fatalf("a palm in region %d", g.RegionAt(x, y))
				}
			case tSnow:
				if z < 36 {
					t.Fatalf("snow at height %d", z)
				}
			}
		}
	}
	if palms == 0 {
		t.Error("no palms")
	}
}

// Only the nine points around are looked at: none further off may be near enough
// to matter, or the land would jump where the nine change.
func TestRegionsHaveNoSeams(t *testing.T) {
	g := &World{Spec: regionSpec(), Seed: 2}
	for i := range 200_000 {
		x, y := i%447*29-6000, i/447*31-6000
		px, py := g.bent(x, y)
		cx, cy := int32(math.Floor(px)), int32(math.Floor(py))
		near, far := math.Inf(1), math.Inf(1)
		for j := int32(-2); j <= 2; j++ {
			for i := int32(-2); i <= 2; i++ {
				qx, qy := g.point(cx+i, cy+j)
				d := math.Hypot(qx-px, qy-py)
				if max(i, -i, j, -j) < 2 {
					near = min(near, d)
				} else {
					far = min(far, d)
				}
			}
		}
		if far-near < MaxBlend {
			t.Fatalf("at %d, %d a point left out is only %.3f further than the nearest", x, y, far-near)
		}
	}
}
