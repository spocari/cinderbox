package script

import (
	"errors"
	"fmt"
	"slices"
)

// Quest is how spells are come by in destruction mode.
type Quest struct {
	Steps  []Step  // for each of Spells
	Last   int     // the spell that ends it
	Flying int     // the points that let players fly
	Tower  float64 // part of a wizard's tower that must go for its spell
	Town   float64 // part of a town that must go until it counts as destroyed
}

// Step is what one spell asks for, all of it. One that has neither points nor a tower is
// there from the start.
type Step struct {
	In     bool // the quest has this spell at all
	Points int  // the total that gives it
	Tower  int  // how many towers have to fall
}

type jsQuest struct {
	Start  []string `json:"start"`
	Points []jsStep `json:"points"`
	Towers []jsStep `json:"towers"`
	Flying int      `json:"flying"`
	Tower  float64  `json:"tower"`
	Town   float64  `json:"town"`
}

type jsStep struct {
	Spell string `json:"spell"`
	At    int    `json:"at"`
}

func (e *Engine) quest(in *jsQuest) (*Quest, error) {
	q := &Quest{Steps: make([]Step, len(e.Spells)), Tower: in.Tower, Town: in.Town, Flying: in.Flying}
	set := func(name string, s Step) error {
		i := slices.IndexFunc(e.Spells, func(s Spell) bool { return s.Name == name })
		if i < 0 {
			return fmt.Errorf("there is no spell called %q", name)
		}
		if q.Steps[i].In {
			return fmt.Errorf("%s is in it twice", name)
		}
		s.In = true
		q.Steps[i], q.Last = s, i
		return nil
	}
	if len(in.Start) == 0 || len(in.Towers) == 0 {
		return nil, errors.New("it needs spells to start with, and towers: the last one's spell is what it is about")
	}
	if !(q.Tower > 0 && q.Tower <= 1 && q.Town > 0 && q.Town <= 1) {
		return nil, errors.New("tower and town, the part of one that has to go, are above 0 and at most 1")
	}
	for _, n := range in.Start {
		if err := set(n, Step{}); err != nil {
			return nil, err
		}
	}
	for _, p := range in.Points {
		if p.At < 1 {
			return nil, fmt.Errorf("%s: at must be 1 or more", p.Spell)
		}
		if err := set(p.Spell, Step{Points: p.At}); err != nil {
			return nil, err
		}
	}
	for i, p := range in.Towers {
		if p.At < 0 || i > 0 && p.At < in.Towers[i-1].At {
			return nil, fmt.Errorf("%s: at must not be less than that of the tower before", p.Spell)
		}
		if err := set(p.Spell, Step{Points: p.At, Tower: i + 1}); err != nil {
			return nil, err
		}
	}
	return q, nil
}

// Has reports whether so many points and fallen towers give a spell.
func (q *Quest) Has(spell, points, towers int) bool {
	s := q.Steps[spell]
	return s.In && points >= s.Points && towers >= s.Tower
}
