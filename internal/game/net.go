package game

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"

	"cinderbox/internal/gen"
	"cinderbox/internal/script"
	"cinderbox/internal/sim"
)

// What goes between a game and a player elsewhere. There is no network here:
// a Follower makes bytes, a Mirror reads them, and any ordered, reliable
// connection can carry them. Land is never sent, only the seed; of a chunk
// that comes into view its delta, then what changes in it.

// Hello is what a Mirror needs before the first frame.
type Hello struct {
	Rules uint64 // script.Engine.Hash: both sides must have the same rules
	World string
	Mode  string
	Seed  uint64
	Tick  uint32
	You   uint8
}

// Follower sends one player what is around them.
type Follower struct {
	g    *Game
	id   uint8
	have map[sim.At]bool
}

// Follow starts sending to a player.
func (g *Game) Follow(id uint8) (*Follower, Hello) {
	g.follow++
	return &Follower{g: g, id: id, have: map[sim.At]bool{}},
		Hello{Rules: g.Engine.Hash, World: g.Meta.World, Mode: g.Meta.Mode, Seed: g.Meta.Seed, Tick: g.w.Tick, You: id}
}

// Stop ends it.
func (f *Follower) Stop() { f.g.follow-- }

const (
	fine    = 32.0 // steps in a voxel that places are sent in
	fineDir = 256 / (2 * math.Pi)
)

type writer struct{ b []byte }

func (w *writer) n(v int)        { w.b = binary.AppendUvarint(w.b, uint64(v)) }
func (w *writer) i(v int)        { w.b = binary.AppendVarint(w.b, int64(v)) }
func (w *writer) at(a sim.At)    { w.i(a.X); w.i(a.Y) }
func (w *writer) f(v float64)    { w.i(int(math.Floor(v * fine))) }
func (w *writer) s(v string)     { v = v[:min(len(v), 200)]; w.n(len(v)); w.b = append(w.b, v...) }
func (w *writer) byte(v ...byte) { w.b = append(w.b, v...) }

// Frame is what happened in the last step, for this player. Call it once
// after each Step.
func (f *Follower) Frame() []byte {
	g := f.g
	i := slices.IndexFunc(g.players, func(p *Player) bool { return p.ID == f.id })
	if i < 0 {
		return nil
	}
	me := ChunkAt(g.players[i].X, g.players[i].Y)
	sees := func(at sim.At, r int) bool {
		return (at.X-me.X)*(at.X-me.X)+(at.Y-me.Y)*(at.Y-me.Y) <= r*r+r
	}
	near := func(x, y float64) bool { return sees(ChunkAt(x, y), g.radius) }
	w := &writer{}
	w.n(int(g.w.Tick))
	w.n(g.Meta.Points)
	w.n(len(g.Meta.Sites))
	for _, s := range g.Meta.Sites {
		w.i(s.X)
		w.i(s.Y)
		done := 0
		if s.Done {
			done = 1
		}
		w.n(s.Lost<<1 | done)
	}

	var gone, news, changed []sim.At
	for at := range f.have {
		if !sees(at, g.radius+1) || g.w.Chunk(at) == nil {
			gone = append(gone, at)
		}
	}
	for _, at := range gone {
		delete(f.have, at)
	}
	for _, c := range g.w.Chunks() {
		switch {
		case f.have[c.At]:
			if len(g.changes[c.At]) > 0 {
				changed = append(changed, c.At)
			}
		case sees(c.At, g.radius):
			f.have[c.At] = true
			news = append(news, c.At)
		}
	}
	w.n(len(gone))
	for _, at := range gone {
		w.at(at)
	}
	w.n(len(news))
	for _, at := range news {
		w.at(at)
		w.b = sim.AppendDelta(w.b, g.w.Chunk(at).Delta())
	}
	w.n(len(changed))
	for _, at := range changed {
		w.at(at)
		w.b = sim.AppendDelta(w.b, g.changes[at])
	}

	w.n(len(g.players))
	for _, p := range g.players {
		flags := byte(0)
		for i, on := range []bool{p.Walking, p.Casting, p.Flying} {
			if on {
				flags |= 1 << i
			}
		}
		w.byte(p.ID, byte(p.Pick), flags, byte(int(math.Floor(p.Face*fineDir))))
		w.s(p.Name)
		w.f(p.X)
		w.f(p.Y)
		w.f(p.Z)
	}
	list(w, g.shots, func(s *Shot) bool { return near(s.X, s.Y) }, func(s *Shot) {
		w.n(s.ID)
		w.f(s.X)
		w.f(s.Y)
		w.f(s.Z)
		w.f(s.Size)
		w.f(s.Glow)
		w.n(int(s.Color))
		w.s(s.Model)
	})
	list(w, g.w.Flying(), func(d sim.Debris) bool { return near(float64(d.X>>16), float64(d.Y>>16)) }, func(d sim.Debris) {
		w.i(int(d.X >> 16))
		w.i(int(d.Y >> 16))
		w.i(int(d.Z >> 16))
		w.byte(byte(d.Cell.Mat()))
	})
	list(w, g.events, func(e Event) bool { return e.Kind == Say || e.Kind >= Fell || near(e.X, e.Y) }, func(e Event) {
		w.byte(byte(e.Kind))
		w.s(e.Name)
		w.f(e.X)
		w.f(e.Y)
		w.f(e.Z)
		w.f(e.Size)
		w.n(int(e.Color))
	})
	return w.b
}

func list[T any](w *writer, all []T, ok func(T) bool, put func(T)) {
	n := 0
	for _, x := range all {
		if ok(x) {
			n++
		}
	}
	w.n(n)
	for _, x := range all {
		if ok(x) {
			put(x)
		}
	}
}

// ErrFrame is a frame that can't be read.
var ErrFrame = errors.New("game: broken frame")

// Mirror is a game followed from elsewhere. It is a Scene.
type Mirror struct {
	You     uint8
	w       *sim.World
	players []Player
	shots   []Shot
	flying  []sim.Debris
	events  []Event
	points  int
	quest   Quest
	land    *gen.World
}

// NewMirror starts an empty copy of the game that said hello. e has this
// side's rules; its scripts are never run.
func NewMirror(e *script.Engine, h Hello) (*Mirror, error) {
	if e.Hash != h.Rules {
		return nil, errors.New("the other side plays by other rules")
	}
	spec, err := SpecOf(e, h.World)
	if err != nil {
		return nil, err
	}
	if err := checkMode(e, h.Mode); err != nil {
		return nil, err
	}
	land := &gen.World{Spec: spec, Seed: LandSeed(h.Seed)}
	m := &Mirror{You: h.You, w: sim.New(e.Rules, land, h.Seed), land: land, quest: Quest{Mode: h.Mode}}
	m.w.Tick = h.Tick
	return m, nil
}

func (m *Mirror) World() *sim.World    { return m.w }
func (m *Mirror) Players() []Player    { return m.players }
func (m *Mirror) Shots() []Shot        { return m.shots }
func (m *Mirror) Flying() []sim.Debris { return m.flying }
func (m *Mirror) Events() []Event      { return m.events }
func (m *Mirror) Points() int          { return m.points }
func (m *Mirror) Quest() Quest         { return m.quest }
func (m *Mirror) Land() *gen.World     { return m.land }

type reader struct {
	b   []byte
	bad bool
}

func (r *reader) n() int {
	v, n := binary.Uvarint(r.b)
	if n <= 0 || v > 1<<40 {
		r.bad, r.b = true, nil
		return 0
	}
	r.b = r.b[n:]
	return int(v)
}
func (r *reader) i() int {
	v, n := binary.Varint(r.b)
	if n <= 0 || v > 1<<50 || v < -1<<50 {
		r.bad, r.b = true, nil
		return 0
	}
	r.b = r.b[n:]
	return int(v)
}
func (r *reader) take(n int) []byte {
	if n < 0 || n > len(r.b) {
		r.bad, r.b = true, nil
		return make([]byte, min(max(n, 0), 256))
	}
	b := r.b[:n]
	r.b = r.b[n:]
	return b
}

// count is how many things follow, each of a byte at least.
func (r *reader) count() int {
	n := r.n()
	if n > len(r.b) {
		r.bad, r.b = true, nil
		return 0
	}
	return n
}
func (r *reader) at() sim.At { x := r.i(); return sim.At{X: x, Y: r.i()} }
func (r *reader) f() float64 { return float64(r.i()) / fine }
func (r *reader) s() string  { return string(r.take(min(r.n(), 256))) }
func (r *reader) delta() sim.Delta {
	d, rest, err := sim.ReadDelta(r.b)
	if err != nil {
		r.bad, rest = true, nil
	}
	r.b = rest
	return d
}

// Apply takes in one frame. Frames must come whole and in order.
func (m *Mirror) Apply(b []byte) error {
	r := &reader{b: b}
	m.w.Tick = uint32(r.n())
	m.points = r.n()
	m.quest.Sites = m.quest.Sites[:0]
	for range r.count() {
		s := Site{X: r.i(), Y: r.i()}
		n := r.n()
		s.Lost, s.Done = n>>1, n&1 != 0
		m.quest.Sites = append(m.quest.Sites, s)
	}
	for range r.count() {
		m.w.Unload(r.at())
	}
	for range r.count() {
		at := r.at()
		d := r.delta()
		if r.bad {
			break
		}
		m.w.Load(at, d)
	}
	for range r.count() {
		at := r.at()
		m.w.Apply(at, r.delta())
	}
	m.players = m.players[:0]
	for range r.count() {
		h := r.take(4)
		p := Player{ID: h[0], Pick: int(h[1]), Walking: h[2]&1 != 0, Casting: h[2]&2 != 0, Flying: h[2]&4 != 0, Face: float64(h[3]) / fineDir}
		p.Name = r.s()
		p.X, p.Y, p.Z = r.f(), r.f(), r.f()
		m.players = append(m.players, p)
	}
	m.shots = m.shots[:0]
	for range r.count() {
		m.shots = append(m.shots, Shot{ID: r.n(), X: r.f(), Y: r.f(), Z: r.f(), Size: r.f(), Glow: r.f(), Color: uint32(r.n()), Model: r.s()})
	}
	m.flying = m.flying[:0]
	for range r.count() {
		x, y, z := int64(r.i()), int64(r.i()), int64(r.i())
		m.flying = append(m.flying, sim.Debris{X: x << 16, Y: y << 16, Z: z << 16, Cell: sim.Cell(r.take(1)[0])})
	}
	m.events = m.events[:0]
	for range r.count() {
		k := EventKind(r.take(1)[0])
		m.events = append(m.events, Event{Kind: k, Name: r.s(), X: r.f(), Y: r.f(), Z: r.f(), Size: r.f(), Color: uint32(r.n())})
	}
	if r.bad || len(r.b) != 0 {
		return fmt.Errorf("%w at tick %d", ErrFrame, m.w.Tick)
	}
	return nil
}

// AppendInput writes an Input as bytes, ReadInput reads it back.
func AppendInput(b []byte, in Input) []byte {
	w := &writer{b}
	flags := byte(0)
	for i, on := range []bool{in.Up, in.Down, in.Fly, in.Cast} {
		if on {
			flags |= 1 << i
		}
	}
	w.byte(flags, byte(in.Pick), byte(int8(max(-1, min(1, in.Move[0]))*127)), byte(int8(max(-1, min(1, in.Move[1]))*127)))
	for _, v := range in.Aim {
		w.f(v)
	}
	return w.b
}

func ReadInput(b []byte) (Input, error) {
	r := &reader{b: b}
	h := r.take(4)
	in := Input{Up: h[0]&1 != 0, Down: h[0]&2 != 0, Fly: h[0]&4 != 0, Cast: h[0]&8 != 0, Pick: int(h[1]),
		Move: [2]float64{float64(int8(h[2])) / 127, float64(int8(h[3])) / 127}}
	in.Aim = [3]float64{r.f(), r.f(), r.f()}
	if r.bad || len(r.b) != 0 {
		return Input{}, errors.New("game: broken input")
	}
	return in, nil
}
