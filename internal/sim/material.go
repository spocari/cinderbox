package sim

import "fmt"

// Kind is how a material moves.
type Kind uint8

const (
	Empty  Kind = iota
	Solid       // stays where it is while something holds it up
	Powder      // falls and piles up
	Liquid      // falls and spreads
	Gas         // rises and wanders; fire is one
	Void        // the sky above the world: swallows what enters
)

// Kinds are the names data uses.
var Kinds = map[string]Kind{"empty": Empty, "solid": Solid, "powder": Powder, "liquid": Liquid, "gas": Gas}

// Mat is a material's number: its place in Rules.Materials.
type Mat uint8

// MaxMaterials is how many materials there can be, the three below included.
const MaxMaterials = 128

// Materials every world has.
const (
	Air      Mat = 0
	Bedrock  Mat = 1 // the lowest layer everywhere; nothing breaks it
	Sky      Mat = 2 // above the highest layer
	Unloaded Mat = 3 // what is seen of chunks that aren't there: a wall
)

// Chance is a probability out of 65536.
type Chance uint32

// Always is the chance of what always happens.
const Always Chance = 1 << 16

// Odds turns a probability into a Chance; any above 0 stays above 0.
func Odds(p float64) Chance {
	switch {
	case !(p > 0):
		return 0
	case p >= 1:
		return Always
	}
	return max(1, Chance(p*float64(Always)))
}

// Material is what a voxel can be made of. The numbers come from scripts.
type Material struct {
	Name    string
	Kind    Kind
	Density uint8 // the denser sinks in the less dense, among what moves

	// Solids.
	Hardness uint16 // what a blast spends to break one voxel, in tenths
	Reach    uint8  // how many voxels it can stick out sideways unsupported
	Breaks   Mat    // what it turns into when it loses support or is thrown
	Grip     uint16 // how it holds on to its like, in tenths; 0: no part of rigid pieces
	hang     uint8  // support lost for each voxel sideways: 255/Reach

	// What moves.
	Fall   uint8  // voxels a step
	Flow   uint8  // liquids: how far one looks for a way down
	Wander uint8  // liquids: steps one goes on over level ground before it rests, up to 63
	Move   Chance // chance to move at all in a step: low is thick or slow
	Slide  Chance // powders: chance to slide off a slope

	// Change with time.
	Decay  Chance // chance in a step to turn into Into
	Into   Mat
	Into2  Mat    // or, at Into2At, into this
	Into2P Chance //
	Emit   Mat    // what it puts into empty neighbours
	EmitP  Chance

	Points uint16 // what a voxel of it is worth in a building, in hundredths; the game counts them

	// Looks. The view reads these; the simulation doesn't.
	Colors []uint32 // 0xRRGGBB, one picked for each voxel
	Alpha  uint8
	Glow   uint8

	reacts, slow, timed bool
}

// Reaction is what happens when voxel A has B for a neighbour.
type Reaction struct {
	Chance  Chance
	A, B    Mat   // what they become
	Blast   uint8 // power of an explosion there, 0 none
	Exposed bool  // only when the voxel above B is empty
}

// Rules are the materials and reactions of a world, ready to run.
type Rules struct {
	Materials []Material
	Blast     Shape // what blasts set off by reactions do
	byName    map[string]Mat
	reactions []Reaction // [0] is none
	table     []uint16   // [a*MaxMaterials+b]: every step
	slowTable []uint16   // the same for random ticks
}

// NewRules are rules with only the built-in materials.
func NewRules() *Rules {
	r := &Rules{
		byName:    map[string]Mat{},
		Blast:     Shape{Throw: Odds(0.35)},
		reactions: make([]Reaction, 1),
		table:     make([]uint16, MaxMaterials*MaxMaterials),
		slowTable: make([]uint16, MaxMaterials*MaxMaterials),
	}
	r.add(Material{Name: "air", Kind: Empty})
	r.add(Material{Name: "bedrock", Kind: Solid, Hardness: 65535, Reach: 255, Alpha: 255, Colors: []uint32{0x2b2833, 0x322e3a, 0x262430}})
	r.add(Material{Name: "sky", Kind: Void})
	r.add(Material{Name: "unloaded", Kind: Solid, Hardness: 65535, Reach: 255})
	r.Materials[Bedrock].Breaks, r.Materials[Unloaded].Breaks = Bedrock, Unloaded
	return r
}

func (r *Rules) add(m Material) Mat {
	id := Mat(len(r.Materials))
	r.Materials = append(r.Materials, m)
	r.byName[m.Name] = id
	return id
}

// Declare adds a material by name only, so that others can refer to it.
func (r *Rules) Declare(name string) (Mat, error) {
	if name == "" {
		return 0, fmt.Errorf("a material without a name")
	}
	if _, ok := r.byName[name]; ok {
		return 0, fmt.Errorf("material %q is there twice", name)
	}
	if len(r.Materials) == MaxMaterials {
		return 0, fmt.Errorf("more than %d materials", MaxMaterials)
	}
	return r.add(Material{Name: name}), nil
}

// Define fills in a declared material.
func (r *Rules) Define(id Mat, m Material) {
	m.Name = r.Materials[id].Name
	if m.Reach > 0 {
		m.hang = max(1, 255/m.Reach)
	}
	if m.Fall == 0 {
		m.Fall = 1
	}
	m.Wander = min(m.Wander, 63)
	if m.Breaks == Air && m.Kind == Solid {
		m.Breaks = id
	}
	m.timed = m.Decay > 0 || m.EmitP > 0
	m.reacts, m.slow = r.Materials[id].reacts, r.Materials[id].slow
	r.Materials[id] = m
}

// Lookup finds a material by its name. The sky and what isn't loaded can't
// be had.
func (r *Rules) Lookup(name string) (Mat, bool) {
	m, ok := r.byName[name]
	return m, ok && m != Sky && m != Unloaded
}

// React sets what a does to b. slow reactions happen on random ticks, now
// and then anywhere, and let the world sleep.
func (r *Rules) React(a, b Mat, x Reaction, slow bool) error {
	if len(r.reactions) == 1<<16 {
		return fmt.Errorf("too many reactions")
	}
	t := r.table
	if slow {
		t = r.slowTable
		r.Materials[a].slow = true
	} else {
		r.Materials[a].reacts = true
	}
	t[int(a)*MaxMaterials+int(b)] = uint16(len(r.reactions))
	r.reactions = append(r.reactions, x)
	return nil
}
