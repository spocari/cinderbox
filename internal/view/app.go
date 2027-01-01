// Package view is the game on a screen: it draws a game.Scene, turns mouse
// and keys into a game.Input and plays the sounds. It uses Ebitengine,
// ebistack for everything made of voxels, spocari/ui for the boxes and
// spocari/tracker for sound.
package view

import (
	"cmp"
	"fmt"
	"image/color"
	"io/fs"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"cinderbox/internal/game"
	"cinderbox/internal/script"
	"cinderbox/internal/sim"
	"cinderbox/internal/store"
)

// Shelf is where worlds are kept, each under a name.
type Shelf interface {
	List() []string // the last one played first
	Open(name string) store.Files
}

// Options are how the program was started.
type Options struct {
	Rules  fs.FS // the scripts; read again on F5
	Shelf  Shelf
	World  string // start this kind of world at once...
	Seed   string // ...with this seed
	Mode   string // of new worlds: game.Free or game.Destruction
	Radius int    // chunks loaded around the player
	Name   string
}

// App is the whole program, an ebiten.Game.
type App struct {
	opt    Options
	engine *script.Engine
	w, h   int
	menu   *menu
	play   *play
	snd    *sounds
	models *models
	notes  []note
	ticks  int
	bad    string // why the rules can't be used
}

type note struct {
	text string
	till int
}

// New makes the program.
func New(o Options) (*App, error) {
	a := &App{opt: o, w: 640, h: 360}
	if a.opt.Name == "" {
		a.opt.Name = "player"
	}
	var err error
	if a.models, err = loadModels(); err != nil {
		return nil, err
	}
	if a.snd, err = loadSounds(); err != nil {
		return nil, err
	}
	if a.engine, err = script.Load(o.Rules, a.log); err != nil {
		return nil, err
	}
	if a.menu, err = newMenu(a); err != nil {
		return nil, err
	}
	if o.World != "" {
		a.start(o.World, o.Seed)
	}
	return a, nil
}

func (a *App) log(s string) {
	fmt.Println(s)
	a.say(s)
}

func (a *App) say(s string) {
	a.notes = append(a.notes, note{s, a.ticks + 60*6})
	if len(a.notes) > 5 {
		a.notes = a.notes[1:]
	}
}

// start opens a world, new or kept.
func (a *App) start(world, seed string) {
	if seed == "" {
		seed = fmt.Sprint(rand.Uint32())
	}
	seed = strings.Map(func(r rune) rune { // it becomes part of a folder's name
		if r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return '_'
	}, seed)
	if a.opt.Mode != game.Free && a.engine.Quest != nil {
		world += " (" + a.opt.Mode + ")"
	}
	a.open(world + " " + seed)
}

// open opens a world by the name it is kept under: its kind, its mode in
// brackets if it has one, and its seed.
func (a *App) open(name string) {
	world, mode, seed := split(name)
	p, err := newPlay(a, a.opt.Shelf.Open(name), world, mode, seed)
	if err != nil {
		a.log(err.Error())
		return
	}
	p.intro()
	a.play = p
}

// split takes a kept world's name apart. The seed is the last word; kinds of
// worlds may have several.
func split(name string) (world, mode, seed string) {
	world = name
	if i := strings.LastIndexByte(name, ' '); i > 0 {
		world, seed = name[:i], name[i+1:]
	}
	if w, ok := strings.CutSuffix(world, " ("+game.Destruction+")"); ok {
		return w, game.Destruction, seed
	}
	return world, game.Free, seed
}

// Layout picks a screen whose shorter side is some 400 pixels, whole times
// smaller than the window.
func (a *App) Layout(ow, oh int) (int, int) {
	s := max(1, int(math.Round(float64(min(ow, oh))/400)))
	a.w, a.h = max(1, (ow+s-1)/s), max(1, (oh+s-1)/s)
	return a.w, a.h
}

// Close saves what is being played.
func (a *App) Close() {
	if a.play != nil {
		a.play.save()
	}
}

// Update runs 60 times a second.
func (a *App) Update() error {
	a.ticks++
	if ebiten.IsWindowBeingClosed() {
		a.Close()
		return ebiten.Termination
	}
	for len(a.notes) > 0 && a.notes[0].till < a.ticks {
		a.notes = a.notes[1:]
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF11) {
		ebiten.SetFullscreen(!ebiten.IsFullscreen())
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF5) {
		a.reload()
	}
	if a.play == nil {
		a.menu.update()
		return nil
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) && a.play.eyes() {
		a.play.peek(false)
		return nil
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		a.play.save()
		a.play = nil
		a.menu.fill()
		a.snd.click()
		return nil
	}
	a.play.update()
	return nil
}

// reload reads the rules again and goes on in the same world.
func (a *App) reload() {
	e, err := script.Load(a.opt.Rules, a.log)
	if err != nil {
		a.log(err.Error())
		return
	}
	a.engine = e
	if p := a.play; p != nil {
		p.peek(false)
		p.save()
		n, err := newPlay(a, p.files, p.g.Meta.World, p.g.Meta.Mode, "")
		if err != nil {
			a.log(err.Error())
			return
		}
		n.cam, n.turn, n.tilt, n.zoom = p.cam, p.turn, p.tilt, p.zoom
		n.pick, n.fly = min(p.pick, len(e.Spells)-1), p.fly
		n.learn()
		a.play = n
	}
	a.say("Rules read again")
}

// Draw draws the screen. Ebitengine may call it before the first Update, and
// before the first Update after anything changed.
func (a *App) Draw(dst *ebiten.Image) {
	if a.play != nil {
		a.play.draw(dst)
	} else {
		a.menu.draw(dst)
	}
	a.drawNotes(dst)
}

// play is a world being played.
type play struct {
	a     *App
	files store.Files
	g     *game.Game // the authority; here it runs in the same program
	scene game.Scene // what is drawn; for a player elsewhere, a game.Mirror
	me    uint8

	land    *terrain
	hud     *hud
	eye     *eye // the view through the player's eyes, once it was asked for
	cam     camera
	turn    float64 // where the camera's angle is going
	tilt    float64 // and its pitch
	drag    bool    // the mouse is turning the camera
	mx, my  int     // where it was
	runs    []run
	zoom    float64
	pick    int
	fly     bool
	stats   bool
	aim     [3]float64
	aimed   bool
	order   []*sim.Chunk
	parts   []*patch
	was     map[int][3]float64 // where shots were in the step before
	now     map[int][3]float64
	from    [3]float64 // where the player was, and is
	to      [3]float64
	half    bool // between two steps
	flash   []flash
	gains   []gain
	known   []bool // the spells the player has
	banners []banner
	shake   float64 // how far the picture shakes, in pixels
	saved   int
	ticks   int
	simMS   float64
	drawMS  float64
	quads   [sim.Height][]quad
	aloft   aloft
	spots   []spot // the players' shadows
	marks   []spot // and the places below those in the air
	first   bool
	click   bool // the button went down since the last step
}

type flash struct {
	x, y, z, r, age float64
	col             uint32
}

// gain is points just made, floating up from where that was.
type gain struct {
	x, y, z, age float64
	n            int
}

// turn0 is the angle a world is first seen at.
const turn0 = math.Pi / 4

func newPlay(a *App, files store.Files, world, mode, seed string) (*play, error) {
	g, err := game.Open(a.engine, files, game.Options{World: world, Mode: mode, Seed: seed, Radius: a.opt.Radius}, a.log)
	if err != nil {
		return nil, err
	}
	p := &play{a: a, files: files, g: g, scene: g, zoom: 4, turn: turn0, tilt: pitch0, first: true}
	if p.me, err = g.Join(a.opt.Name); err != nil {
		return nil, err
	}
	p.learn()
	p.land = newTerrain(g.World())
	if p.hud, err = newHUD(p); err != nil {
		return nil, err
	}
	p.cam = camera{angle: p.turn, pitch: p.tilt, scale: p.zoom}
	p.follow()
	p.from = p.to
	p.cam.x, p.cam.y, p.cam.z = p.to[0], p.to[1], p.to[2]+4
	p.cam.set(a.w, a.h)
	p.look(time.Minute)
	return p, nil
}

func (p *play) player() game.Player {
	for _, q := range p.scene.Players() {
		if q.ID == p.me {
			return q
		}
	}
	return game.Player{}
}

// follow takes in where things are after a step.
func (p *play) follow() {
	q := p.player()
	p.from, p.to = p.to, [3]float64{q.X, q.Y, q.Z}
	p.was, p.now = p.now, map[int][3]float64{}
	for _, s := range p.scene.Shots() {
		p.now[s.ID] = [3]float64{s.X, s.Y, s.Z}
	}
}

func (p *play) save() {
	if err := p.g.Save(); err != nil {
		p.a.log("can't save: " + err.Error())
	}
}

// eyes reports whether the view is the one through the player's eyes.
func (p *play) eyes() bool { return p.eye != nil && p.eye.on }

// tip turns, tilts and zooms the camera.
func (p *play) tip(mx, my int) {
	k, hit := ebiten.IsKeyPressed, inpututil.IsKeyJustPressed
	if k(ebiten.KeyQ) {
		p.turn -= 0.03
	}
	if k(ebiten.KeyE) {
		p.turn += 0.03
	}
	if k(ebiten.KeyR) {
		p.tilt += 0.02
	}
	if k(ebiten.KeyV) {
		p.tilt -= 0.02
	}
	// Dragging with the right or middle button takes the land along: sideways
	// turns it, up and down tips it.
	hold := ebiten.IsMouseButtonPressed(ebiten.MouseButtonRight) || ebiten.IsMouseButtonPressed(ebiten.MouseButtonMiddle)
	if hold && p.drag {
		p.turn -= float64(mx-p.mx) * 0.012
		p.tilt += float64(my-p.my) * 0.008
	}
	p.drag, p.mx, p.my = hold, mx, my
	if hit(ebiten.KeyC) { // back to how it was, the short way round
		p.turn = turn0 + math.Round((p.turn-turn0)/(2*math.Pi))*2*math.Pi
		p.tilt = pitch0
	}
	p.tilt = min(max(p.tilt, pitchMin), pitchMax)
	p.cam.angle += (p.turn - p.cam.angle) * 0.35
	p.cam.pitch += (p.tilt - p.cam.pitch) * 0.35
	if hit(ebiten.KeyMinus) {
		p.zoom = max(2, p.zoom-1)
	}
	if hit(ebiten.KeyEqual) {
		p.zoom = min(8, p.zoom+1)
	}
	p.cam.scale += (p.zoom - p.cam.scale) * 0.25
	if math.Abs(p.zoom-p.cam.scale) < 0.02 {
		p.cam.scale = p.zoom
	}
}

func (p *play) update() {
	p.ticks++
	p.cam.set(p.a.w, p.a.h)
	k := func(k ebiten.Key) bool { return ebiten.IsKeyPressed(k) }
	hit := inpututil.IsKeyJustPressed

	if hit(ebiten.KeyG) {
		p.peek(!p.eyes())
	}
	mx, my := ebiten.CursorPosition()
	over := false // the mouse is busy with something else than casting
	if p.eyes() {
		over = !p.steer()
		p.hud.update(-1, -1) // there is no cursor
	} else {
		over = p.hud.update(mx, my)
		p.tip(mx, my)
	}
	if can := game.CanFly(p.a.engine, p.scene); hit(ebiten.KeyF) && !can {
		p.a.say(fmt.Sprintf("You can fly from %d points", p.a.engine.Quest.Flying))
	} else if hit(ebiten.KeyF) {
		p.fly = !p.fly
	} else if !can {
		p.fly = false
	}
	if hit(ebiten.KeyF3) {
		p.stats = !p.stats
	}
	// Cutting the world off above some height shows what is inside it.
	if hit(ebiten.KeyPageDown) || hit(ebiten.KeyBracketLeft) {
		if p.land.cut == sim.Height {
			p.land.cut = min(sim.Height, int(p.player().Z)+10)
		} else {
			p.land.cut = max(2, p.land.cut-2)
		}
	}
	if hit(ebiten.KeyPageUp) || hit(ebiten.KeyBracketRight) {
		if p.land.cut += 2; p.land.cut > int(p.player().Z)+12 {
			p.land.cut = sim.Height
		}
	}
	n := len(p.a.engine.Spells)
	// The digits pick in the row the picked spell is in, X goes to the next.
	for k, r := 0, rows(p.a.engine.Spells); k < len(r); k++ {
		at := slices.Index(r[k], p.pick)
		if at < 0 {
			continue
		}
		for i := range min(len(r[k]), 10) {
			if hit(ebiten.KeyDigit0+ebiten.Key((i+1)%10)) && p.has(r[k][i]) {
				p.pick = r[k][i]
			}
		}
		if hit(ebiten.KeyX) {
			next := r[(k+1)%len(r)]
			p.pick = p.step(next, min(at, len(next)-1)-1, 1)
		}
		break
	}
	if _, w := ebiten.Wheel(); w != 0 && n > 0 {
		all := make([]int, n)
		for i := range all {
			all[i] = i
		}
		d := 1
		if w > 0 {
			d = -1
		}
		p.pick = p.step(all, p.pick, d)
	}

	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) && !over {
		p.click = true // it may be up again before the next step
	}
	if p.half = !p.half; p.half {
		var in game.Input
		x, y := 0.0, 0.0
		if k(ebiten.KeyD) || k(ebiten.KeyArrowRight) {
			x++
		}
		if k(ebiten.KeyA) || k(ebiten.KeyArrowLeft) {
			x--
		}
		if k(ebiten.KeyS) || k(ebiten.KeyArrowDown) {
			y++
		}
		if k(ebiten.KeyW) || k(ebiten.KeyArrowUp) {
			y--
		}
		if l := math.Hypot(x, y); l > 0 {
			x, y = x/l, y/l
		}
		in.Move = [2]float64{x*p.cam.cos + y*p.cam.sin, y*p.cam.cos - x*p.cam.sin}
		in.Up, in.Down, in.Fly = k(ebiten.KeySpace), k(ebiten.KeyShift), p.fly
		in.Pick, in.Aim = p.pick, p.aim
		in.Cast = (p.click || ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)) && !over && !p.first
		p.click = false
		t := time.Now()
		p.g.Step(map[uint8]game.Input{p.me: in})
		p.simMS += (float64(time.Since(t).Microseconds())/1000 - p.simMS) * 0.1
		p.follow()
		p.events()
	}
	if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		p.first = false // the click that opened the world isn't a spell
	}
	at := p.between(p.from, p.to)
	p.cam.x += (at[0] - p.cam.x) * 0.15
	p.cam.y += (at[1] - p.cam.y) * 0.15
	p.cam.z += (at[2] + 4 - p.cam.z) * 0.08
	p.cam.set(p.a.w, p.a.h)
	if p.eyes() {
		p.eye.z += (at[2] + eyeHigh - p.eye.z) * 0.35
		p.aim, p.aimed = p.gaze()
	} else {
		p.aim, p.aimed = p.cam.pick(p.scene.World(), float64(mx), float64(my), p.land.cut)
	}

	keep := p.flash[:0]
	for _, f := range p.flash {
		if f.age += 1.0 / 14; f.age < 1 {
			keep = append(keep, f)
		}
	}
	p.flash = keep
	left := p.gains[:0]
	for _, g := range p.gains {
		if g.age += 1.0 / 90; g.age < 1 {
			left = append(left, g)
		}
	}
	p.gains = left
	if len(p.banners) > 0 {
		if p.banners[0].left--; p.banners[0].left <= 0 {
			p.banners = p.banners[1:]
		}
	}
	if p.shake *= 0.94; p.shake < 0.5 {
		p.shake = 0
	}
	p.a.snd.music(true)
	if p.ticks-p.saved > 60*10 {
		p.saved = p.ticks
		p.save()
	}
	if p.eyes() {
		p.eye.send(p.scene.World(), p.land, at[0], at[1], 4*time.Millisecond)
	} else {
		p.look(4 * time.Millisecond)
	}
}

func (p *play) events() {
	for _, e := range p.scene.Events() {
		switch e.Kind {
		case game.Sound:
			d := math.Hypot(math.Hypot(e.X-p.cam.x, e.Y-p.cam.y), e.Z-p.cam.z)
			p.a.snd.play(e.Name, e.Size/(1+d*d/3000))
		case game.Flash:
			if len(p.flash) < 40 {
				p.flash = append(p.flash, flash{e.X, e.Y, e.Z, e.Size, 0, e.Color})
			}
		case game.Shake:
			d := math.Hypot(math.Hypot(e.X-p.cam.x, e.Y-p.cam.y), e.Z-p.cam.z)
			p.shake = max(p.shake, min(9, e.Size/12)*(1-d/max(e.Size, 1)))
		case game.Score:
			if len(p.gains) < 60 {
				p.gains = append(p.gains, gain{e.X, e.Y, e.Z, 0, int(e.Size)})
			}
		case game.Fell, game.Learn, game.Win, game.Soar:
			p.cheer(e)
		case game.Say:
			p.a.say(e.Name)
		}
	}
}

func (p *play) between(a, b [3]float64) [3]float64 {
	k := 1.0
	if p.half {
		k = 0.5
	}
	return [3]float64{a[0] + (b[0]-a[0])*k, a[1] + (b[1]-a[1])*k, a[2] + (b[2]-a[2])*k}
}

// look finds the chunks on screen and paints what changed in them.
func (p *play) look(limit time.Duration) {
	p.order = p.order[:0]
	for _, c := range p.scene.World().Chunks() {
		if p.cam.sees(c.At) {
			p.order = append(p.order, c)
		}
	}
	far := func(c *sim.Chunk) float64 {
		return math.Hypot(float64(c.X*tile+tile/2)-p.cam.x, float64(c.Y*tile+tile/2)-p.cam.y)
	}
	slices.SortFunc(p.order, func(a, b *sim.Chunk) int {
		return cmp.Compare(far(a), far(b))
	})
	p.land.update(p.order, limit)
	p.parts = p.parts[:0]
	for _, c := range p.order {
		if q := p.land.patches[c.At]; p.cam.seesPatch(q) {
			p.parts = append(p.parts, q)
		}
	}
	// Back to front, or a layer's sides would cover the edge of the chunk
	// before it.
	back := func(q *patch) float64 { return float64(q.c.X)*p.cam.sin + float64(q.c.Y)*p.cam.cos }
	slices.SortFunc(p.parts, func(a, b *patch) int { return cmp.Compare(back(a), back(b)) })
}

var sky = color.RGBA{0x1b, 0x20, 0x2c, 255}

func (p *play) draw(dst *ebiten.Image) {
	t := time.Now()
	if p.eyes() {
		p.drawEye(dst)
	} else {
		p.drawLand(dst)
	}
	p.hud.draw(dst)
	p.drawBanner(dst)
	p.drawMS += (float64(time.Since(t).Microseconds())/1000 - p.drawMS) * 0.1
}

// drawLand is the usual view, from above.
func (p *play) drawLand(dst *ebiten.Image) {
	dst.Fill(sky)
	p.cam.set(p.a.w, p.a.h) // the window may have changed since the last Update
	calm := p.cam
	t1 := float64(p.ticks)
	p.cam.w += 2 * int(p.shake*math.Sin(t1*1.9))
	p.cam.h += 2 * int(p.shake*0.7*math.Sin(t1*2.7+1))
	p.sort()
	p.findShadows()
	for z := range sim.Height {
		p.land.drawLayer(dst, &p.cam, p.parts, z)
		p.drawShadows(dst, z)
		p.a.models.quads(dst, &p.cam, p.quads[z])
		p.drawThings(dst, z)
	}
	p.drawLight(dst)
	p.drawMarks(dst)
	p.drawOutlines(dst)
	p.drawAim(dst)
	p.drawGains(dst, func(x, y, z float64) (float64, float64, bool) {
		sx, sy := p.cam.project(x, y, z)
		return sx, sy, true
	})
	p.cam = calm
}
