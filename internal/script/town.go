package script

import (
	"errors"
	"fmt"

	"cinderbox/internal/gen"
	"cinderbox/internal/sim"
)

type jsStreet struct {
	Material string `json:"material"`
	Wide     int    `json:"wide"`
	Wander   int    `json:"wander"`
	Apart    int    `json:"apart"`
}

// jsPart is a thing in a town. Which words count depends on where it stands.
type jsPart struct {
	Thing string   `json:"thing"`
	Share *float64 `json:"share"`
	Least int      `json:"least"`
	Most  int      `json:"most"`
	Every int      `json:"every"`
	Count int      `json:"count"`
	From  float64  `json:"from"`
	To    *float64 `json:"to"`
}

type jsTown struct {
	Name   string    `json:"name"`
	Share  float64   `json:"share"`
	Holds  bool      `json:"holds"`
	In     []string  `json:"in"`
	Radius int       `json:"radius"`
	Ways   int       `json:"ways"`
	Gap    int       `json:"gap"`
	Street jsStreet  `json:"street"`
	Lanes  *jsStreet `json:"lanes"`
	Square *struct {
		Half     int    `json:"half"`
		Material string `json:"material"`
		Thing    string `json:"thing"`
	} `json:"square"`
	Wall *struct {
		Material string `json:"material"`
		High     int    `json:"high"`
		Thick    int    `json:"thick"`
		Gate     int    `json:"gate"`
		Tower    string `json:"tower"`
	} `json:"wall"`
	Houses []jsPart `json:"houses"`
	Along  []jsPart `json:"along"`
	Yards  []jsPart `json:"yards"`
	Stalls *jsPart  `json:"stalls"`
}

// towns makes the towns of a world ready.
func (e *Engine) towns(s *gen.Spec, in *jsWorld, r *jsRules, stamps map[string][]gen.Stamp) error {
	q := in.Towns
	s.Towns = gen.Towns{Every: q.Every, Chance: q.Chance, Skirt: q.Skirt}
	if q.Skirt < 4 {
		return errors.New("towns: skirt must be 4 or more")
	}
	if len(q.Kinds) == 0 {
		return errors.New("towns: it has no kinds")
	}
	for _, name := range q.Kinds {
		var t *jsTown
		for i := range r.Towns {
			if r.Towns[i].Name == name {
				t = &r.Towns[i]
			}
		}
		if t == nil {
			return fmt.Errorf("there is no town called %q", name)
		}
		k, err := e.town(t, r, stamps)
		if err != nil {
			return fmt.Errorf("town %s: %w", name, err)
		}
		if k.In, err = regionsIn(s, t.In); err != nil {
			return fmt.Errorf("town %s: %w", name, err)
		}
		if w := k.Wall.Tower; w != nil && w.Stamps[0].W > q.Skirt {
			return fmt.Errorf("town %s: its wall's towers must not be wider than the skirt", name)
		}
		if need := k.Reach(q.Skirt); q.Every <= need {
			return fmt.Errorf("town %s: it needs %d voxels with its skirt, so every must be more", name, need)
		}
		s.Towns.Kinds = append(s.Towns.Kinds, k)
	}
	return nil
}

func (e *Engine) town(in *jsTown, r *jsRules, stamps map[string][]gen.Stamp) (gen.Town, error) {
	out := gen.Town{Name: in.Name, Holds: in.Holds, Share: in.Share, Radius: in.Radius, Ways: in.Ways, Gap: max(0, in.Gap)}
	var bad error
	mat := func(name string) sim.Mat {
		m, err := e.mat(name)
		if err != nil {
			bad = err
		}
		return m
	}
	piece := func(name string) gen.Piece {
		for _, t := range r.Things {
			if t.Name == name {
				return gen.Piece{Stamps: stamps[name], Sink: t.Sink, Soft: t.Soft}
			}
		}
		bad = fmt.Errorf("there is no thing called %q", name)
		return gen.Piece{}
	}
	if !(in.Share > 0) {
		return out, errors.New("share must be above 0")
	}
	if in.Radius < 16 || in.Radius > 400 {
		return out, errors.New("radius must be from 16 to 400")
	}
	if in.Ways < 1 || in.Ways > 2 {
		return out, errors.New("ways must be 1 or 2")
	}
	way := func(q *jsStreet) gen.Street {
		if q.Wide < 1 || q.Wide > 31 || q.Wander < 0 || q.Wander > in.Radius/4 {
			bad = errors.New("a street is 1 to 31 wide and wanders less than a quarter of the radius")
		}
		return gen.Street{Mat: mat(q.Material), Wide: q.Wide, Wander: q.Wander, Apart: q.Apart}
	}
	out.Street = way(&in.Street)
	if in.Lanes != nil {
		if out.Lanes = way(in.Lanes); in.Lanes.Apart < 16 {
			return out, errors.New("lanes must be 16 or more apart")
		}
	}
	if q := in.Square; q != nil {
		if q.Half < 1 || q.Half > in.Radius/2 {
			return out, errors.New("half a square is from 1 to half the radius")
		}
		out.Square, out.Paved = q.Half, mat(q.Material)
		if q.Thing != "" {
			p := piece(q.Thing)
			out.Middle = &p
		}
	}
	if q := in.Wall; q != nil {
		if q.High < 3 || q.High > 30 || q.Thick < 1 || q.Thick > 8 || q.Gate < 1 || q.Gate > 15 {
			return out, errors.New("a wall is 3 to 30 high and 1 to 8 thick, its gate 1 to 15 wide")
		}
		out.Wall = gen.Wall{Mat: mat(q.Material), High: q.High, Thick: q.Thick, Gate: q.Gate}
		if q.Tower != "" {
			p := piece(q.Tower)
			out.Wall.Tower = &p
		}
	}
	if in.Holds && out.Middle == nil {
		return out, errors.New("it holds something, so its square needs a thing")
	}
	or1 := func(p *float64) float64 {
		if p != nil {
			return *p
		}
		return 1
	}
	for _, h := range in.Houses {
		out.Houses = append(out.Houses, gen.House{Piece: piece(h.Thing), Share: max(0, or1(h.Share)), Least: h.Least, Most: h.Most, From: h.From, To: or1(h.To)})
	}
	for _, h := range in.Along {
		if h.Every < 2 {
			return out, fmt.Errorf("%s: every must be 2 or more", h.Thing)
		}
		out.Along = append(out.Along, gen.Row{Piece: piece(h.Thing), Every: h.Every})
	}
	for _, h := range in.Yards {
		out.Yards = append(out.Yards, gen.Yard{Piece: piece(h.Thing), Count: min(h.Count, 1000), From: h.From, To: or1(h.To)})
	}
	if h := in.Stalls; h != nil {
		out.Stalls = gen.Yard{Piece: piece(h.Thing), Count: min(h.Count, 1000)}
	}
	return out, bad
}
