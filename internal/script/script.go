// Package script reads the game's rules, spells and worlds from JavaScript
// with github.com/hajimehoshi/ekuma.
//
// Materials and reactions are read once and become tables, so the automaton
// never waits for a script. Scripts run again only when a spell is cast,
// when something shot arrives and on their own timers.
package script

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io/fs"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hajimehoshi/ekuma"

	"cinderbox/internal/gen"
	"cinderbox/internal/sim"
)

//go:embed prelude.js
var prelude string

// How long scripts may run.
var (
	LoadLimit = 20 * time.Second // reading the rules
	CallLimit = time.Second      // one cast, hit or tick
)

// ErrDead is what every call gives once a script had to be stopped.
var ErrDead = errors.New("the scripts were stopped")

// Spell is what the screen needs to know of a spell.
type Spell struct {
	Name   string            `json:"name"`
	Hint   string            `json:"hint"`
	Row    int               `json:"row"`   // of the bar it is in, from 0 up
	Every  float64           `json:"every"` // seconds between casts while held; 0: once a press
	Icon   []string          `json:"icon"`
	Colors map[string]string `json:"colors"`
}

// World is a kind of world to make from a seed.
type World struct {
	Name, Hint string
	Spec       gen.Spec
}

// Host is what scripts do things to.
type Host interface {
	Sim() *sim.World
	Time() float64
	Shoot(Shot)
	Push(x, y, z, r, speed float64)
	Sound(name string, x, y, z, volume float64)
	Flash(x, y, z, r float64, color uint32)
	Shake(x, y, z, r float64)
	Say(text string)
}

// Shot is something flying towards a place.
type Shot struct {
	ID         int
	From, To   [3]float64
	Speed      float64 // voxels a second
	Drop       float64 // voxels a second, each second
	Size, Glow float64
	Color      uint32
	Model      string
	Fuse       float64 // seconds until it goes off by itself, bouncing till then; 0: goes off where it strikes
	Steps      bool    // the script wants to hear of it on its way
}

// Engine is the scripts of a game, loaded.
type Engine struct {
	Rules  *sim.Rules
	Spells []Spell
	Worlds []World
	Quest  *Quest // nil: there is only free play
	Hash   uint64 // of the scripts' text

	vm     ekuma.VM
	engine ekuma.Value
	ctx    context.Context // of the call into Go that is going on
	host   Host
	block  *block // the thing being built, while loading
	log    func(string)
	dead   bool
	timers int
	seed   uint64 // for random numbers while there is no world
}

type jsMaterial struct {
	Name     string   `json:"name"`
	Tags     []string `json:"tags"`
	Kind     string   `json:"kind"`
	Density  uint8    `json:"density"`
	Hardness float64  `json:"hardness"`
	Reach    uint8    `json:"reach"`
	Grip     float64  `json:"grip"`
	Breaks   string   `json:"breaks"`
	Fall     uint8    `json:"fall"`
	Flow     uint8    `json:"flow"`
	Wander   uint8    `json:"wander"`
	Move     *float64 `json:"move"`
	Slide    float64  `json:"slide"`
	Decay    float64  `json:"decay"`
	Into     string   `json:"into"`
	Or       string   `json:"or"`
	OrChance float64  `json:"orChance"`
	Emit     string   `json:"emit"`
	EmitP    float64  `json:"emitChance"`
	Colors   []string `json:"colors"`
	Alpha    *float64 `json:"alpha"`
	Glow     float64  `json:"glow"`
	Ash      string   `json:"ash"`    // these two are for reactions in the
	Tinder   float64  `json:"tinder"` // scripts, and mean nothing here
	Points   float64  `json:"points"`
}

type jsReaction struct {
	From    string  `json:"from"`
	With    string  `json:"with"`
	A       string  `json:"a"`
	B       string  `json:"b"`
	Chance  float64 `json:"chance"`
	Blast   uint8   `json:"blast"`
	Exposed bool    `json:"exposed"`
	Slow    bool    `json:"slow"`
}

type jsWorld struct {
	Name   string      `json:"name"`
	Hint   string      `json:"hint"`
	Base   float64     `json:"base"`
	Hills  []gen.Hills `json:"hills"`
	Layers [][2]any    `json:"layers"`
	Sea    *struct {
		Height   int    `json:"height"`
		Material string `json:"material"`
		Shore    string `json:"shore"`
		Beach    int    `json:"beach"`
	} `json:"sea"`
	Peaks *struct {
		Height   int    `json:"height"`
		Material string `json:"material"`
	} `json:"peaks"`
	Caves *struct {
		Wide     float64 `json:"wide"`
		Apart    float64 `json:"apart"`
		Material string  `json:"material"`
		UpTo     int     `json:"upTo"`
	} `json:"caves"`
	Veins []struct {
		Material string  `json:"material"`
		Scale    float64 `json:"scale"`
		Above    float64 `json:"above"`
		From     int     `json:"from"`
		To       int     `json:"to"`
	} `json:"veins"`
	Things []struct {
		Thing  string   `json:"thing"`
		Every  int      `json:"every"`
		Chance float64  `json:"chance"`
		On     []string `json:"on"`
		Patch  float64  `json:"patch"`
		In     []string `json:"in"`
	} `json:"things"`
	Regions *jsRegions `json:"regions"`
	Towns   *struct {
		Every  int      `json:"every"`
		Chance float64  `json:"chance"`
		Skirt  int      `json:"skirt"`
		Kinds  []string `json:"kinds"`
	} `json:"towns"`
}

type jsThing struct {
	Name     string `json:"name"`
	Variants int    `json:"variants"`
	Size     [3]int `json:"size"`
	Sink     int    `json:"sink"`
	Soft     bool   `json:"soft"`
}

type jsRules struct {
	Materials []jsMaterial `json:"materials"`
	Reactions []jsReaction `json:"reactions"`
	Blast     struct {
		Throw      float64 `json:"throw"`
		Fill       string  `json:"fill"`
		FillChance float64 `json:"fillChance"`
	} `json:"blast"`
	Spells []Spell   `json:"spells"`
	Things []jsThing `json:"things"`
	Towns  []jsTown  `json:"towns"`
	Worlds []jsWorld `json:"worlds"`
	Quest  *jsQuest  `json:"quest"`
}

// source gives scripts their random numbers from the world, so that a seed
// settles them too.
type source struct{ e *Engine }

func (s source) Uint64() uint64 { return s.e.rand() }

func (e *Engine) rand() uint64 {
	if e.host != nil && e.block == nil {
		w := e.host.Sim()
		return uint64(w.Rand())<<32 | uint64(w.Rand())
	}
	e.seed += 0x9e3779b97f4a7c15
	x := (e.seed ^ e.seed>>30) * 0xbf58476d1ce4e5b9
	x = (x ^ x>>27) * 0x94d049bb133111eb
	return x ^ x>>31
}

var _ rand.Source = source{}

// Load runs every .js file of a folder, by name, and makes its rules ready.
// log gets what scripts print and what goes wrong in them later.
func Load(files fs.FS, log func(string)) (*Engine, error) {
	names, err := fs.Glob(files, "*.js")
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, errors.New("no rules: there are no .js files")
	}
	slices.Sort(names)
	e := &Engine{log: log}
	e.vm.SetRandomSource(source{e})
	e.vm.SetClock(func() time.Time {
		if e.host == nil {
			return time.Unix(0, 0)
		}
		return time.Unix(0, 0).Add(time.Duration(e.host.Time() * float64(time.Second)))
	})
	ctx, cancel := context.WithTimeout(context.Background(), LoadLimit)
	defer cancel()
	if err := e.vm.Global().Set(ctx, "__host", e.functions(ctx)); err != nil {
		return nil, err
	}
	run := func(name, src string) error {
		s, err := e.vm.ParseScript(ctx, name, src)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if _, err := s.Evaluate(ctx); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		return nil
	}
	if err := run("prelude.js", prelude); err != nil {
		return nil, err
	}
	if e.engine, err = e.vm.Global().Get(ctx, "__engine"); err != nil {
		return nil, err
	}
	sum := fnv.New64a()
	_, _ = sum.Write([]byte(prelude))
	for _, n := range names {
		b, err := fs.ReadFile(files, n)
		if err != nil {
			return nil, err
		}
		b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) // Git may have changed them
		_, _ = sum.Write(b)
		if err := run(n, "\"use strict\";"+string(b)); err != nil {
			return nil, err
		}
	}
	v, err := e.engine.Call(ctx, "rules")
	if err != nil {
		return nil, err
	}
	d := json.NewDecoder(bytes.NewReader([]byte(v.String())))
	d.DisallowUnknownFields() // so that a misspelt word is found
	var r jsRules
	if err := d.Decode(&r); err != nil {
		return nil, fmt.Errorf("rules: %w", err)
	}
	if e.Rules, err = compile(&r); err != nil {
		return nil, fmt.Errorf("rules: %w", err)
	}
	e.Hash = sum.Sum64()
	e.Spells = r.Spells
	if r.Quest != nil {
		if e.Quest, err = e.quest(r.Quest); err != nil {
			return nil, fmt.Errorf("quest: %w", err)
		}
	}
	stamps := map[string][]gen.Stamp{}
	for i, t := range r.Things {
		if t.Size[0] < 1 || t.Size[1] < 1 || t.Size[2] < 1 || max(t.Size[0], t.Size[1]) > gen.MaxStamp || t.Size[2] > sim.Height {
			return nil, fmt.Errorf("thing %s: size %v; at most %d×%d×%d", t.Name, t.Size, gen.MaxStamp, gen.MaxStamp, sim.Height)
		}
		for n := range max(1, min(t.Variants, 64)) {
			b := &block{gen.Stamp{W: t.Size[0], D: t.Size[1], H: t.Size[2], Cells: make([]int16, t.Size[0]*t.Size[1]*t.Size[2])}}
			for i := range b.Cells {
				b.Cells[i] = -1
			}
			e.block = b
			if _, err := e.engine.Call(ctx, "build", i, n); err != nil {
				return nil, fmt.Errorf("thing %s: %w", t.Name, err)
			}
			b.Prune(t.Sink + 1)
			stamps[t.Name] = append(stamps[t.Name], b.Stamp)
		}
	}
	e.block = nil
	for i := range r.Worlds {
		w, err := e.world(&r.Worlds[i], &r, stamps)
		if err != nil {
			return nil, fmt.Errorf("world %s: %w", r.Worlds[i].Name, err)
		}
		e.Worlds = append(e.Worlds, w)
	}
	if len(e.Worlds) == 0 {
		return nil, errors.New("rules: there is no world")
	}
	return e, nil
}

// world makes a world's spec ready: names become materials.
func (e *Engine) world(in *jsWorld, r *jsRules, stamps map[string][]gen.Stamp) (World, error) {
	out := World{Name: in.Name, Hint: in.Hint, Spec: gen.Spec{Base: in.Base, Hills: in.Hills}}
	s := &out.Spec
	var bad error
	mat := func(name string) sim.Mat {
		if name == "" {
			return sim.Air
		}
		m, err := e.mat(name)
		if err != nil {
			bad = err
		}
		return m
	}
	if err := checkHills(in.Hills); err != nil {
		return out, err
	}
	s.Layers = layers(in.Layers, mat)
	if in.Regions != nil {
		if err := regions(s, in, mat); err != nil {
			return out, err
		}
	} else if len(s.Layers) == 0 {
		return out, errors.New("it has no layers")
	}
	if q := in.Sea; q != nil {
		s.Sea, s.Water, s.Shore, s.Beach = q.Height, mat(q.Material), mat(q.Shore), q.Beach
	}
	if q := in.Peaks; q != nil {
		s.Peak, s.PeakAt = mat(q.Material), q.Height
	}
	if q := in.Caves; q != nil {
		s.Caves, s.CaveOf, s.Deep, s.DeepTo = q.Wide, max(1, q.Apart), mat(q.Material), q.UpTo
	}
	for _, v := range in.Veins {
		s.Veins = append(s.Veins, gen.Vein{Mat: mat(v.Material), Scale: max(1, v.Scale), Above: v.Above, From: v.From, To: v.To})
	}
	for _, t := range in.Things {
		x := gen.Things{Name: t.Thing, Stamps: stamps[t.Thing], Every: t.Every, Chance: t.Chance, Patch: t.Patch}
		if x.Stamps == nil {
			return out, fmt.Errorf("there is no thing called %q", t.Thing)
		}
		if t.Every < 4 {
			return out, fmt.Errorf("%s: every must be 4 or more", t.Thing)
		}
		for _, d := range r.Things {
			if d.Name == t.Thing {
				x.Sink, x.Soft = d.Sink, d.Soft
			}
		}
		var err error
		if x.In, err = regionsIn(s, t.In); err != nil {
			return out, fmt.Errorf("%s: %w", t.Thing, err)
		}
		for _, n := range t.On {
			x.On[mat(n)] = true
		}
		s.Things = append(s.Things, x)
	}
	if in.Towns != nil {
		if err := e.towns(s, in, r, stamps); err != nil {
			return out, err
		}
	}
	return out, bad
}

func checkHills(l []gen.Hills) error {
	for _, h := range l {
		if !(h.Scale >= 1) {
			return errors.New("hills need a scale of 1 or more")
		}
	}
	return nil
}

func layers(in [][2]any, mat func(string) sim.Mat) (out []gen.Layer) {
	for _, l := range in {
		name, _ := l[0].(string)
		thick, ok := l[1].(float64)
		if !ok {
			thick = sim.Height
		}
		out = append(out, gen.Layer{Mat: mat(name), Thick: int(thick)})
	}
	return out
}

// Color reads #rrggbb.
func Color(s string) (uint32, error) {
	n, err := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	if err != nil || len(s) != 7 || s[0] != '#' {
		return 0, fmt.Errorf("%q isn't a colour like #ff8000", s)
	}
	return uint32(n), nil
}

func compile(in *jsRules) (*sim.Rules, error) {
	r := sim.NewRules()
	ids := make([]sim.Mat, len(in.Materials))
	for i, m := range in.Materials {
		id, err := r.Declare(m.Name)
		if err != nil {
			return nil, err
		}
		ids[i] = id
	}
	find := func(name string, or sim.Mat) (sim.Mat, error) {
		if name == "" {
			return or, nil
		}
		m, ok := r.Lookup(name)
		if !ok {
			return 0, fmt.Errorf("no material is called %q", name)
		}
		return m, nil
	}
	byte255 := func(p *float64, or float64) uint8 {
		if p != nil {
			or = *p
		}
		return uint8(math.Round(255 * min(1, max(0, or))))
	}
	for i := range in.Materials {
		m := &in.Materials[i]
		bad := func(err error) error { return fmt.Errorf("material %s: %w", m.Name, err) }
		kind, ok := sim.Kinds[m.Kind]
		if !ok || kind == sim.Empty {
			return nil, bad(fmt.Errorf("kind %q is none of solid, powder, liquid, gas", m.Kind))
		}
		x := sim.Material{Kind: kind, Density: m.Density, Hardness: uint16(min(65535, max(0, m.Hardness*10))), Reach: m.Reach, Grip: uint16(min(6000, max(0, math.Ceil(m.Grip*10)))),
			Fall: m.Fall, Flow: min(m.Flow, sim.MaxFlow), Wander: m.Wander, Slide: sim.Odds(m.Slide), Decay: sim.Odds(m.Decay), Into2P: sim.Odds(m.OrChance),
			Points: uint16(min(65535, max(0, math.Round(m.Points*100)))), EmitP: sim.Odds(m.EmitP), Alpha: byte255(m.Alpha, 1), Glow: byte255(&m.Glow, 0)}
		x.Move = sim.Always
		if m.Move != nil {
			x.Move = sim.Odds(*m.Move)
		}
		if kind == sim.Solid && m.Reach == 0 {
			return nil, bad(errors.New("a solid needs reach, how far it sticks out unsupported (255: never falls)"))
		}
		var err error
		for _, ref := range []struct {
			to   *sim.Mat
			name string
		}{{&x.Breaks, m.Breaks}, {&x.Into, m.Into}, {&x.Into2, m.Or}, {&x.Emit, m.Emit}} {
			if *ref.to, err = find(ref.name, sim.Air); err != nil {
				return nil, bad(err)
			}
		}
		if kind == sim.Solid && m.Reach < 255 && m.Breaks == "" {
			return nil, bad(errors.New("a solid that can fall needs breaks, what it falls as"))
		}
		if len(m.Colors) == 0 {
			return nil, bad(errors.New("it has no colors"))
		}
		for _, c := range m.Colors {
			n, err := Color(c)
			if err != nil {
				return nil, bad(err)
			}
			x.Colors = append(x.Colors, n)
		}
		r.Define(ids[i], x)
	}
	for _, q := range in.Reactions {
		bad := func(err error) error { return fmt.Errorf("reaction %s + %s: %w", q.From, q.With, err) }
		var m [4]sim.Mat
		for i, n := range []string{q.From, q.With, q.A, q.B} {
			var err error
			if m[i], err = find(n, sim.Air); err != nil {
				return nil, bad(err)
			}
		}
		if !(q.Chance > 0) {
			return nil, bad(errors.New("chance must be above 0"))
		}
		if err := r.React(m[0], m[1], sim.Reaction{Chance: sim.Odds(q.Chance), A: m[2], B: m[3], Blast: q.Blast, Exposed: q.Exposed}, q.Slow); err != nil {
			return nil, bad(err)
		}
	}
	fill, err := find(in.Blast.Fill, sim.Air)
	if err != nil {
		return nil, fmt.Errorf("blasts: %w", err)
	}
	r.Blast = sim.Shape{Throw: sim.Odds(in.Blast.Throw), Fill: fill, FillP: sim.Odds(in.Blast.FillChance)}
	return r, nil
}

// call runs one of the prelude's functions.
func (e *Engine) call(limit time.Duration, name string, args ...any) (ekuma.Value, error) {
	if e.dead {
		return ekuma.Undefined(), ErrDead
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	v, err := e.engine.Call(ctx, name, args...)
	if err == nil {
		return v, nil
	}
	var in *ekuma.InternalError
	if ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.As(err, &in) {
		e.dead = true
		err = fmt.Errorf("%w: %v", ErrDead, err)
	}
	e.log(err.Error())
	return ekuma.Undefined(), err
}

// Dead reports whether the scripts were stopped and will do no more.
func (e *Engine) Dead() bool { return e.dead }

// Attach has the scripts act on a host from now on. What they had waiting
// is forgotten.
func (e *Engine) Attach(h Host) {
	e.host = h
	e.timers = 0
	_, _ = e.call(CallLimit, "reset")
}

// Cast casts spell i towards a place, from another.
func (e *Engine) Cast(i int, to, from [3]float64, first bool) {
	_, _ = e.call(CallLimit, "cast", i, to[0], to[1], to[2], from[0], from[1], from[2], first)
	e.timers = 1 // it may have set some; Tick finds out
}

// Hit says that a shot struck; Gone that it left the world.
func (e *Engine) Hit(id int, x, y, z float64) {
	_, _ = e.call(CallLimit, "hit", id, x, y, z)
	e.timers = 1
}

func (e *Engine) Gone(id int) { _, _ = e.call(CallLimit, "gone", id) }

// Fly says where a shot is on its way.
func (e *Engine) Fly(id int, x, y, z float64) { _, _ = e.call(CallLimit, "fly", id, x, y, z) }

// Tick runs the timers that are due.
func (e *Engine) Tick() {
	if e.timers == 0 || e.dead {
		return
	}
	v, err := e.call(CallLimit, "tick", e.host.Time())
	if err == nil && v.Type() == ekuma.TypeNumber {
		e.timers = v.Int()
	}
}
