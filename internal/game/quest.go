package game

import (
	"fmt"
	"math"
	"slices"

	"cinderbox/internal/gen"
	"cinderbox/internal/script"
)

// In destruction mode spells are earned: some by the world's points, the
// strongest by destroying wizard's towers, too, the last of which is victory.
// Flying takes points as well. Which spell asks for what is in the rules (script.Quest). All players of a world
// earn together.
//
// What is kept is only how much of each town was destroyed. Which spells are
// known follows from that and the points.

// Modes of a world. One without a mode is of free play.
const (
	Free        = ""
	Destruction = "destruction"
)

// Site is a town, or a wizard's tower, that something was destroyed of.
type Site struct {
	X    int  `json:"x"` // its middle
	Y    int  `json:"y"`
	Lost int  `json:"lost"` // voxels
	Done bool `json:"done"` // it counts as destroyed
}

// Quest is how far a world has come.
type Quest struct {
	Mode  string
	Sites []Site
}

// checkMode refuses a mode that there isn't.
func checkMode(e *script.Engine, mode string) error {
	switch {
	case mode != Free && mode != Destruction:
		return fmt.Errorf("there is no mode called %q", mode)
	case mode == Destruction && e.Quest == nil:
		return fmt.Errorf("the rules have no quest, so there is no %s mode", mode)
	}
	return nil
}

func (g *Game) Quest() Quest     { return Quest{g.Meta.Mode, g.Meta.Sites} }
func (g *Game) Land() *gen.World { return g.gen }

// siteAt is the town with its middle at a place.
func siteAt(land *gen.World, s Site) *gen.Site { return land.TownAt(s.X, s.Y) }

// Towers is how many wizard's towers were destroyed.
func (q Quest) Towers(land *gen.World) int {
	n := 0
	for _, s := range q.Sites {
		if t := siteAt(land, s); s.Done && t != nil && t.Holds {
			n++
		}
	}
	return n
}

// Known says of each spell whether players have it.
func Known(e *script.Engine, s Scene) []bool {
	q := s.Quest()
	towers := 0
	if q.Mode != Free {
		towers = q.Towers(s.Land())
	}
	out := make([]bool, len(e.Spells))
	for i := range out {
		out[i] = q.Mode == Free || e.Quest != nil && e.Quest.Has(i, s.Points(), towers)
	}
	return out
}

// CanFly says whether players can.
func CanFly(e *script.Engine, s Scene) bool {
	return s.Quest().Mode == Free || e.Quest != nil && s.Points() >= e.Quest.Flying
}

// Goal is a town still to be destroyed.
type Goal struct {
	*gen.Site
	Part float64 // of what has to go, how much is gone
}

// Next is the nearest goal to a place, a wizard's tower or another town; ok is
// false if none is near.
func Next(e *script.Engine, s Scene, tower bool, x, y float64) (goal Goal, ok bool) {
	q := s.Quest()
	if e.Quest == nil {
		return goal, false
	}
	find := func(t *gen.Site) int {
		return slices.IndexFunc(q.Sites, func(o Site) bool { return o.X == t.X && o.Y == t.Y })
	}
	t := s.Land().Nearest(int(math.Floor(x)), int(math.Floor(y)), func(t *gen.Site) bool {
		if t.Holds != tower {
			return false
		}
		i := find(t)
		return i < 0 || !q.Sites[i].Done
	})
	if t == nil {
		return goal, false
	}
	goal.Site = t
	if i := find(t); i >= 0 {
		goal.Part = min(1, float64(q.Sites[i].Lost)/float64(need(e.Quest, t)))
	}
	return goal, true
}

// need is how many voxels of a town have to go.
func need(q *script.Quest, t *gen.Site) int {
	part := q.Town
	if t.Holds {
		part = q.Tower
	}
	return max(1, int(math.Ceil(float64(part*float64(t.Size())))))
}

// wreck counts a voxel of something built that is gone.
func (g *Game) wreck(x, y, z int) {
	t := g.gen.TownAt(x, y)
	if t == nil || !t.Counts(x, y, z) {
		return
	}
	i := slices.IndexFunc(g.Meta.Sites, func(s Site) bool { return s.X == t.X && s.Y == t.Y })
	if i < 0 {
		i = len(g.Meta.Sites)
		g.Meta.Sites = append(g.Meta.Sites, Site{X: t.X, Y: t.Y})
	}
	g.Meta.Sites[i].Lost++
}

// progress sees what the last step has earned.
// In free play that is nothing, but towns fall there, too.
func (g *Game) progress() {
	if g.Engine.Quest == nil {
		return
	}
	for i := range g.Meta.Sites {
		s := &g.Meta.Sites[i]
		if s.Done {
			continue
		}
		if t := siteAt(g.gen, *s); t != nil && s.Lost >= need(g.Engine.Quest, t) {
			s.Done = true
			g.events = append(g.events, Event{Kind: Fell, Name: t.Name, X: float64(s.X), Y: float64(s.Y), Z: float64(t.High)})
		}
	}
	if g.Meta.Mode == Free {
		return
	}
	now := Known(g.Engine, g)
	for i, has := range now {
		if has && !g.known[i] {
			k := Learn
			if i == g.Engine.Quest.Last {
				k = Win
			}
			g.events = append(g.events, Event{Kind: k, Name: g.Engine.Spells[i].Name})
		}
	}
	g.known = now
	if can := CanFly(g.Engine, g); can != g.soars {
		g.soars = can
		if can {
			g.events = append(g.events, Event{Kind: Soar})
		}
	}
}
