package script

import (
	"errors"
	"fmt"
	"slices"

	"cinderbox/internal/gen"
	"cinderbox/internal/sim"
)

type jsRegions struct {
	Apart float64    `json:"apart"`
	Blend float64    `json:"blend"`
	Kinds []jsRegion `json:"kinds"`
}

type jsRegion struct {
	Name   string      `json:"name"`
	Share  *float64    `json:"share"`
	Base   float64     `json:"base"`
	Hills  []gen.Hills `json:"hills"`
	Layers [][2]any    `json:"layers"`
	Shore  string      `json:"shore"`
	Peaks  []struct {
		Height   int    `json:"height"`
		Material string `json:"material"`
	} `json:"peaks"`
}

// regions makes the regions of a world ready.
func regions(s *gen.Spec, in *jsWorld, mat func(string) sim.Mat) error {
	q := in.Regions
	if len(q.Kinds) == 0 || len(q.Kinds) > 32 {
		return errors.New("regions: there must be 1 to 32 kinds")
	}
	if !(q.Apart >= 64) || !(q.Blend >= 1 && q.Blend <= float64(gen.MaxBlend*q.Apart)) {
		return fmt.Errorf("regions: apart must be 64 or more, blend from 1 to %v of it", gen.MaxBlend)
	}
	if in.Base != 0 || in.Hills != nil || in.Layers != nil || in.Peaks != nil || in.Sea != nil && in.Sea.Shore != "" {
		return errors.New("base, hills, layers, peaks and shore belong into its regions")
	}
	s.Regions = gen.Regions{Apart: q.Apart, Blend: q.Blend}
	for _, k := range q.Kinds {
		bad := func(err error) error { return fmt.Errorf("region %s: %w", k.Name, err) }
		r := gen.Region{Name: k.Name, Share: 1, Base: k.Base, Hills: k.Hills, Layers: layers(k.Layers, mat), Shore: mat(k.Shore)}
		if k.Share != nil {
			r.Share = *k.Share
		}
		if !(r.Share > 0) {
			return bad(errors.New("share must be above 0"))
		}
		if len(r.Layers) == 0 {
			return bad(errors.New("it has no layers"))
		}
		if err := checkHills(k.Hills); err != nil {
			return bad(err)
		}
		if slices.ContainsFunc(s.Regions.Kinds, func(o gen.Region) bool { return o.Name == k.Name }) {
			return bad(errors.New("it is there twice"))
		}
		for i, p := range k.Peaks {
			if i > 0 && p.Height <= k.Peaks[i-1].Height {
				return bad(errors.New("peaks must go upwards"))
			}
			r.Peaks = append(r.Peaks, gen.Peak{Mat: mat(p.Material), From: p.Height})
		}
		s.Regions.Kinds = append(s.Regions.Kinds, r)
	}
	return nil
}

// regionsIn finds regions by name. A world without regions has everything.
func regionsIn(s *gen.Spec, names []string) (in gen.In, err error) {
	if len(s.Regions.Kinds) == 0 {
		return 0, nil
	}
	for _, n := range names {
		i := slices.IndexFunc(s.Regions.Kinds, func(r gen.Region) bool { return r.Name == n })
		if i < 0 {
			return 0, fmt.Errorf("there is no region called %q", n)
		}
		in |= 1 << i
	}
	return in, nil
}
