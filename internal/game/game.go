// Package game runs a world: the chunks around its players, the players,
// what they shoot and the scripts. It is the one authority on what happens
// and draws nothing, so it runs as well in a server as in the player's own
// program.
//
// Whoever shows the game reads a Scene. Game is one; Mirror is another, kept
// up from bytes alone (net.go), as another player's machine would.
package game

import (
	"cmp"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"slices"
	"strconv"

	"cinderbox/internal/gen"
	"cinderbox/internal/script"
	"cinderbox/internal/sim"
	"cinderbox/internal/store"
)

// StepsPerSecond is how often Step should be called.
const StepsPerSecond = script.StepsPerSecond

const dt = 1.0 / StepsPerSecond

// Input is what a player wants in one step. It is all a player's machine
// sends.
type Input struct {
	Move [2]float64 // along the world's x and y, at most 1 long
	Up   bool       // jump, swim or fly up
	Down bool       // fly down
	Fly  bool
	Aim  [3]float64 // the place pointed at
	Cast bool
	Pick int // spell
}

// Player is a player as others see them.
type Player struct {
	ID      uint8
	Name    string
	X, Y, Z float64 // between the feet
	Face    float64 // angle in the ground plane
	Pick    int
	Walking bool
	Casting bool
	Flying  bool

	vx, vy, vz float64
	ground     bool
	wait       float64 // seconds until the spell is ready again
	was        bool    // Cast in the step before
}

// Size of a player, in voxels.
const (
	Half = 1.45
	Tall = 9
)

// Shot is something in flight, as it is seen.
type Shot struct {
	ID         int
	X, Y, Z    float64
	Size, Glow float64
	Color      uint32
	Model      string

	s          script.Shot
	vx, vy, vz float64
	age        float64
}

// Event is something to hear, see for a moment or read.
type Event struct {
	Kind    EventKind
	Name    string // of a sound; what is said
	X, Y, Z float64
	Size    float64 // volume of a sound, radius of a flash or a shake
	Color   uint32
}

type EventKind uint8

const (
	Sound EventKind = iota
	Flash
	Say
	Shake
	Score // Size is how many points
	Fell  // a town was destroyed; Name is its kind
	Learn // Name is a spell players have from now on
	Win   // the same, and it was the last
	Soar  // players can fly from now on
)

// Scene is what there is to show.
type Scene interface {
	World() *sim.World
	Players() []Player
	Shots() []Shot
	Flying() []sim.Debris
	Events() []Event // of the last step
	Points() int
	Quest() Quest
	Land() *gen.World
}

// Options are what a game can be started with.
type Options struct {
	World  string // name of a world in the rules, for a new one
	Seed   string // for a new one; a number, or any text
	Mode   string // of a new one: Free or Destruction
	Radius int    // chunks loaded around each player
}

// Meta is what is kept of a world beside its regions.
type Meta struct {
	Format  int                   `json:"format"`
	World   string                `json:"world"`
	Seed    uint64                `json:"seed"`
	Tick    uint32                `json:"tick"`
	Points  int                   `json:"points"`
	Mode    string                `json:"mode,omitempty"`
	Sites   []Site                `json:"sites,omitempty"`
	Players map[string][3]float64 `json:"players"`
}

const metaFile = "world.json"

// Game is a running world.
type Game struct {
	Engine *script.Engine
	Meta   Meta

	w       *sim.World
	gen     *gen.World
	files   store.Files
	store   *store.Store
	radius  int
	ticks   int
	players []*Player
	shots   []*Shot
	events  []Event
	simEv   []sim.Event
	quiet   map[string]int // when a sound may be made again
	broken  map[sim.At]bool
	watch   map[sim.At][]uint64 // score.go
	heaps   []heap
	known   []bool // spells players have
	soars   bool   // they can fly
	log     func(string)
	changes map[sim.At]sim.Delta // of the last step, while anybody follows
	follow  int
	list    []Player
	flat    []Shot
}

// SeedOf makes a seed of what someone typed.
func SeedOf(s string) uint64 {
	if n, err := strconv.ParseUint(s, 10, 64); err == nil {
		return n
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))
	return h.Sum64()
}

// Open goes on with the world kept in files, or starts one there.
func Open(e *script.Engine, files store.Files, o Options, log func(string)) (*Game, error) {
	g := &Game{Engine: e, files: files, radius: max(2, o.Radius), quiet: map[string]int{}, broken: map[sim.At]bool{}, watch: map[sim.At][]uint64{}, log: log}
	b, err := files.Read(metaFile)
	if err != nil {
		return nil, err
	}
	if b != nil {
		if err := json.Unmarshal(b, &g.Meta); err != nil {
			return nil, fmt.Errorf("%s: %w", metaFile, err)
		}
		if g.Meta.Format != 1 {
			return nil, fmt.Errorf("%s: this world is of format %d, this program reads 1", metaFile, g.Meta.Format)
		}
	} else {
		g.Meta = Meta{Format: 1, World: o.World, Seed: SeedOf(o.Seed), Mode: o.Mode}
	}
	if err := checkMode(e, g.Meta.Mode); err != nil {
		return nil, err
	}
	if g.Meta.Players == nil {
		g.Meta.Players = map[string][3]float64{}
	}
	spec, err := SpecOf(e, g.Meta.World)
	if err != nil {
		return nil, err
	}
	g.gen = &gen.World{Spec: spec, Seed: LandSeed(g.Meta.Seed)}
	g.w = sim.New(e.Rules, g.gen, g.Meta.Seed)
	g.w.Tick = g.Meta.Tick
	g.store = store.New(files, e.Rules)
	g.known, g.soars = Known(e, g), CanFly(e, g)
	e.Attach(g)
	return g, nil
}

// SpecOf finds a world among the rules'. No name is the first.
func SpecOf(e *script.Engine, name string) (*gen.Spec, error) {
	for i := range e.Worlds {
		if e.Worlds[i].Name == name || name == "" {
			return &e.Worlds[i].Spec, nil
		}
	}
	return nil, fmt.Errorf("the rules have no world called %q", name)
}

// LandSeed is the generator's seed for a world's.
func LandSeed(seed uint64) uint32 { return uint32(seed ^ seed>>32) }

func (g *Game) World() *sim.World    { return g.w }
func (g *Game) Flying() []sim.Debris { return g.w.Flying() }
func (g *Game) Events() []Event      { return g.events }

func (g *Game) Players() []Player {
	g.list = g.list[:0]
	for _, p := range g.players {
		g.list = append(g.list, *p)
	}
	return g.list
}

func (g *Game) Shots() []Shot {
	g.flat = g.flat[:0]
	for _, s := range g.shots {
		g.flat = append(g.flat, *s)
	}
	return g.flat
}

// Join adds a player, where they were last or on dry land near 0, 0.
func (g *Game) Join(name string) (uint8, error) {
	id := uint8(1)
	for _, p := range g.players {
		if p.Name == name {
			return 0, fmt.Errorf("%s is playing already", name)
		}
		id = max(id, p.ID+1)
	}
	if id == 0 {
		return 0, fmt.Errorf("the game is full")
	}
	x, y := g.gen.Start()
	p := &Player{ID: id, Name: name, X: float64(x + len(g.players)%5*4), Y: float64(y), Z: -1}
	if at, ok := g.Meta.Players[name]; ok {
		p.X, p.Y, p.Z = at[0], at[1], at[2]
	}
	g.players = append(g.players, p)
	g.stream(1 << 30)
	if p.Z < 0 {
		p.Z = float64(script.Top(g.w, int(math.Floor(p.X)), int(math.Floor(p.Y))) + 1)
	}
	return id, nil
}

// Leave takes a player out.
func (g *Game) Leave(id uint8) {
	g.players = slices.DeleteFunc(g.players, func(p *Player) bool {
		if p.ID == id {
			g.Meta.Players[p.Name] = [3]float64{p.X, p.Y, p.Z}
		}
		return p.ID == id
	})
}

// ChunkAt is the chunk a place is in.
func ChunkAt(x, y float64) sim.At { return sim.ChunkOf(int(math.Floor(x)), int(math.Floor(y))) }

// far is how far a chunk is from the nearest player, in chunks squared.
func (g *Game) far(at sim.At) int {
	d := 1 << 30
	for _, p := range g.players {
		c := ChunkAt(p.X, p.Y)
		d = min(d, (at.X-c.X)*(at.X-c.X)+(at.Y-c.Y)*(at.Y-c.Y))
	}
	return d
}

// stream loads the chunks that are missing around the players, the nearest
// first, most at a time, and lets go of those far away.
func (g *Game) stream(most int) {
	r := g.radius
	var want []sim.At
	for _, p := range g.players {
		c := ChunkAt(p.X, p.Y)
		for y := c.Y - r; y <= c.Y+r; y++ {
			for x := c.X - r; x <= c.X+r; x++ {
				at := sim.At{X: x, Y: y}
				if (x-c.X)*(x-c.X)+(y-c.Y)*(y-c.Y) <= r*r+r && g.w.Chunk(at) == nil && !slices.Contains(want, at) {
					want = append(want, at)
				}
			}
		}
	}
	slices.SortFunc(want, func(a, b sim.At) int {
		return cmp.Or(cmp.Compare(g.far(a), g.far(b)), cmp.Compare(a.Y, b.Y), cmp.Compare(a.X, b.X))
	})
	for _, at := range want[:min(most, len(want))] {
		d, err := g.store.Get(at)
		if err != nil && !g.broken[at] {
			g.broken[at] = true
			g.log("kept changes can't be read: " + err.Error())
		}
		g.w.Load(at, d)
		g.gone(at, d)
	}
	var gone []sim.At
	for _, c := range g.w.Chunks() {
		if g.far(c.At) > (r+2)*(r+2) {
			gone = append(gone, c.At)
		}
	}
	for _, at := range gone {
		g.keep(at, g.w.Unload(at))
		delete(g.watch, at)
	}
}

func (g *Game) keep(at sim.At, d sim.Delta) {
	if err := g.store.Put(at, d); err != nil && !g.broken[at] {
		g.broken[at] = true
		g.log("changes can't be kept: " + err.Error())
	}
}

// Save writes what was changed since the last time.
func (g *Game) Save() error {
	g.w.Landed(func() { // what is falling is kept as if it lay where it is
		for _, c := range g.w.Chunks() {
			if c.Edited() {
				g.keep(c.At, c.Delta())
			}
		}
	})
	err := g.store.Flush(func(r sim.At) bool {
		return slices.ContainsFunc(g.w.Chunks(), func(c *sim.Chunk) bool { a, _ := c.Region(); return a == r })
	})
	if err != nil {
		return err
	}
	g.Meta.Tick = g.w.Tick
	for _, p := range g.players {
		g.Meta.Players[p.Name] = [3]float64{p.X, p.Y, p.Z}
	}
	meta := g.Meta
	meta.Points += g.unpaid()
	b, err := json.MarshalIndent(&meta, "", "\t")
	if err != nil {
		return err
	}
	return g.files.Write(metaFile, b)
}

// Step moves everything on by a thirtieth of a second. A player without an
// input stands still.
func (g *Game) Step(in map[uint8]Input) {
	g.ticks++
	g.events = g.events[:0]
	for _, p := range g.players {
		g.walk(p, in[p.ID])
	}
	g.stream(max(1, len(g.players))) // one each: making a chunk takes a browser some 3 ms
	for _, p := range g.players {
		g.cast(p, in[p.ID])
	}
	g.Engine.Tick()
	g.flyShots()
	g.w.Step()
	g.hear()
	g.score()
	g.progress()
	if g.follow > 0 {
		g.changes = map[sim.At]sim.Delta{}
		for _, c := range g.w.Chunks() {
			if d := c.Changes(nil); len(d) > 0 {
				g.changes[c.At] = d
			}
		}
	}
}

func (g *Game) cast(p *Player, in Input) {
	p.wait -= dt
	p.Pick = min(max(in.Pick, 0), len(g.Engine.Spells)-1)
	first := in.Cast && !p.was
	p.was, p.Casting = in.Cast, in.Cast
	if !in.Cast || p.Pick < 0 || !g.known[p.Pick] {
		p.Casting = false
		return
	}
	for _, v := range in.Aim {
		if math.IsNaN(v) || math.Abs(v) > 1e9 {
			return
		}
	}
	s := &g.Engine.Spells[p.Pick]
	if dx, dy := in.Aim[0]-p.X, in.Aim[1]-p.Y; dx != 0 || dy != 0 {
		p.Face = math.Atan2(dy, dx)
	}
	if !first && (s.Every <= 0 || p.wait > 1e-9) || first && p.wait > 1e-9 {
		return
	}
	p.wait = s.Every
	from := [3]float64{p.X + 2.2*math.Cos(p.Face), p.Y + 2.2*math.Sin(p.Face), p.Z + 6.5}
	g.Engine.Cast(p.Pick, in.Aim, from, first)
}

// ---- What scripts ask for (script.Host) ----

func (g *Game) Sim() *sim.World { return g.w }
func (g *Game) Time() float64   { return float64(g.ticks) * dt }

func (g *Game) Sound(name string, x, y, z, volume float64) {
	g.events = append(g.events, Event{Kind: Sound, Name: name, X: x, Y: y, Z: z, Size: volume})
}

func (g *Game) Flash(x, y, z, r float64, c uint32) {
	g.events = append(g.events, Event{Kind: Flash, X: x, Y: y, Z: z, Size: r, Color: c})
}

func (g *Game) Say(text string) { g.events = append(g.events, Event{Kind: Say, Name: text}) }

func (g *Game) Shake(x, y, z, r float64) {
	g.events = append(g.events, Event{Kind: Shake, X: x, Y: y, Z: z, Size: r})
}

// Push throws players away from a place.
func (g *Game) Push(x, y, z, r, speed float64) {
	for _, p := range g.players {
		dx, dy, dz := p.X-x, p.Y-y, p.Z+Tall/2-z
		d := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if d >= r || p.Flying {
			continue
		}
		k := speed * (1 - d/r) / max(d, 1)
		p.vx += dx * k
		p.vy += dy * k
		p.vz += dz*k + speed*(1-d/r)*0.5
	}
}

func (g *Game) Shoot(s script.Shot) {
	if len(g.shots) >= 200 {
		g.Engine.Gone(s.ID)
		return
	}
	t := max(math.Sqrt(sq(s.To[0]-s.From[0])+sq(s.To[1]-s.From[1])+sq(s.To[2]-s.From[2]))/max(s.Speed, 1), dt)
	g.shots = append(g.shots, &Shot{ID: s.ID, X: s.From[0], Y: s.From[1], Z: s.From[2], Size: s.Size, Glow: s.Glow, Color: s.Color, Model: s.Model, s: s,
		vx: (s.To[0] - s.From[0]) / t, vy: (s.To[1] - s.From[1]) / t, vz: (s.To[2]-s.From[2])/t + s.Drop*t/2})
}

func sq(x float64) float64 { return x * x }

// at is the kind of voxel at a place.
func (g *Game) at(x, y, z float64) sim.Kind {
	return g.Engine.Rules.Materials[g.w.Get(int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))).Mat()].Kind
}

func (g *Game) flyShots() {
	const life = 12
	flying := g.shots
	g.shots = nil // a hit may shoot more
	var kept []*Shot
	for _, s := range flying {
		if g.flyShot(s) {
			kept = append(kept, s)
			if s.s.Steps {
				g.Engine.Fly(s.ID, s.X, s.Y, s.Z)
			}
		}
		if s.age > life {
			g.Engine.Gone(s.ID)
			kept = slices.DeleteFunc(kept, func(o *Shot) bool { return o == s })
		}
	}
	g.shots = append(kept, g.shots...)
}

// flyShot moves a shot and reports whether it flies on.
func (g *Game) flyShot(s *Shot) bool {
	s.age += dt
	s.vz -= s.s.Drop * dt
	if s.s.Fuse > 0 && s.age >= s.s.Fuse {
		g.Engine.Hit(s.ID, s.X, s.Y, s.Z)
		return false
	}
	n := int(max(math.Abs(s.vx), math.Abs(s.vy), math.Abs(s.vz))*dt) + 1
	for range n {
		k := dt / float64(n)
		nx, ny, nz := s.X+s.vx*k, s.Y+s.vy*k, s.Z+s.vz*k
		if c := ChunkAt(nx, ny); g.w.Chunk(c) == nil || nz < 0 {
			g.Engine.Gone(s.ID)
			return false
		}
		kind := g.at(nx, ny, nz)
		if s.s.Fuse <= 0 {
			if kind == sim.Solid || kind == sim.Powder || kind == sim.Liquid {
				g.Engine.Hit(s.ID, nx, ny, nz)
				return false
			}
			s.X, s.Y, s.Z = nx, ny, nz
			continue
		}
		hard := func(k sim.Kind) bool { return k == sim.Solid || k == sim.Powder }
		if kind == sim.Liquid {
			s.vx, s.vy, s.vz = s.vx*0.9, s.vy*0.9, s.vz*0.9
		}
		if !hard(kind) {
			s.X, s.Y, s.Z = nx, ny, nz
			continue
		}
		speed := math.Abs(s.vx) + math.Abs(s.vy) + math.Abs(s.vz)
		if hard(g.at(nx, s.Y, s.Z)) {
			s.vx *= -0.5
		}
		if hard(g.at(s.X, ny, s.Z)) {
			s.vy *= -0.5
		}
		if hard(g.at(s.X, s.Y, nz)) {
			s.vz *= -0.45
			s.vx, s.vy = s.vx*0.75, s.vy*0.75
		}
		if speed > 25 {
			g.once("bounce", s.X, s.Y, s.Z, min(1, speed/90), 3)
		}
		break
	}
	return true
}

// once makes a sound that would otherwise be made hundreds of times.
func (g *Game) once(name string, x, y, z, volume float64, every int) {
	if g.ticks >= g.quiet[name] {
		g.quiet[name] = g.ticks + every
		g.Sound(name, x, y, z, volume)
	}
}

// hear turns what the automaton did into sounds, light and shoves.
func (g *Game) hear() {
	g.simEv = g.w.Events(g.simEv[:0])
	fell := 0
	var last sim.Event
	for _, e := range g.simEv {
		x, y, z := float64(e.X), float64(e.Y), float64(e.Z)
		switch e.Kind {
		case sim.EvBlast:
			p := float64(e.Power)
			g.Flash(x, y, z, p*2.4, 0xffc070)
			g.Push(x, y, z, p*2, min(p*5, 130))
			if e.Power >= 12 {
				g.Shake(x, y, z, p*4)
			}
			if e.Power > sim.QuickBlast {
				g.Sound("quake", x, y, z, 3)
			} else if e.Power >= 7 {
				g.once("blast", x, y, z, min(1, 0.4+p/20), 2)
			} else {
				g.once("pop", x, y, z, 0.6, 2)
			}
		case sim.EvCrumble:
			fell++
			last = e
		case sim.EvCrash:
			if e.Power > 60 {
				g.once("crumble", x, y, z, min(1, 0.3+float64(e.Power)/800), 6)
				g.Shake(x, y, z, min(40, float64(e.Power)/20))
			}
		case sim.EvReact:
			if m := &g.Engine.Rules.Materials[e.Mat]; m.Name == "steam" {
				g.once("hiss", x, y, z, 0.5, 8)
			}
		}
	}
	if fell > 12 {
		g.once("crumble", float64(last.X), float64(last.Y), float64(last.Z), min(1, 0.3+float64(fell)/150), 10)
	}
}
