package view

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/spocari/ui"

	"cinderbox/internal/game"
	"cinderbox/internal/gen"
	"cinderbox/internal/script"
	"cinderbox/internal/sim"
	"cinderbox/internal/store"
	"cinderbox/rules"
)

type oneShelf struct{ store.Memory }

func (s oneShelf) List() []string {
	if s.Memory["world.json"] != nil {
		return []string{"Meadows 7"}
	}
	return nil
}
func (s oneShelf) Open(string) store.Files { return s.Memory }

func app(t testing.TB, world string) *App {
	t.Helper()
	a, err := New(Options{Rules: rules.FS, Shelf: oneShelf{store.Memory{}}, World: world, Seed: "7", Radius: 5})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// Ebitengine may draw before it updates, at the start and after any change.
func TestDrawsBeforeUpdate(t *testing.T) {
	dst := ebiten.NewImage(640, 360)
	a := app(t, "")
	a.Draw(dst)
	a.start("Meadows", "7")
	if a.play == nil {
		t.Fatal(a.notes)
	}
	a.Draw(dst)
	a.Layout(1300, 2000)
	a.Draw(dst)
	a.reload()
	a.Draw(dst)
	a.Close()
	a.play = nil
	a.menu.fill()
	a.Draw(dst)
	if l := a.opt.Shelf.List(); len(l) != 1 {
		t.Fatal("the world wasn't kept")
	}
	a.open("Meadows 7")
	a.Draw(dst)
}

func TestCameraThereAndBack(t *testing.T) {
	c := camera{x: 10, y: -20, z: 7, angle: 0.8, pitch: 0.9, scale: 4}
	c.set(640, 360)
	for _, p := range [][3]float64{{0, 0, 0}, {33.5, -7, 20}, {-100, 50, 3}} {
		sx, sy := c.project(p[0], p[1], p[2])
		x, y := c.ground(sx, sy, p[2])
		if math.Hypot(x-p[0], y-p[1]) > 1e-6 {
			t.Errorf("%v came back as %v, %v", p, x, y)
		}
	}
}

// What is pointed at is what is drawn there.
func TestPicksWhatIsSeen(t *testing.T) {
	a := app(t, "Proving ground")
	p := a.play
	w := p.scene.World()
	red, _ := w.Rules.Lookup("tnt")
	for z := 17; z < 24; z++ {
		w.Set(10, -10, z, red)
	}
	p.cam.set(a.w, a.h)
	sx, sy := p.cam.project(10.5, -9.5, 23.5)
	at, ok := p.cam.pick(w, sx, sy, sim.Height)
	if !ok || int(math.Floor(at[0])) != 10 || int(math.Floor(at[1])) != -10 || int(at[2]) != 23 {
		t.Fatalf("picked %v", at)
	}
}

func TestPaintsAgainWhatChanged(t *testing.T) {
	a := app(t, "Proving ground")
	p := a.play
	for range 20 {
		p.update()
	}
	if p.land.Painted != 0 {
		t.Fatalf("%d layers painted though nothing changed", p.land.Painted)
	}
	w := p.scene.World()
	w.Set(5, 5, 16, sim.Air)
	p.update()
	if p.land.Painted == 0 || p.land.Painted > 60 {
		t.Fatalf("one voxel painted %d layers", p.land.Painted)
	}
}

func BenchmarkPaintChunk(b *testing.B) {
	a := app(b, "Meadows")
	p := a.play
	c := p.scene.World().Chunk(game.ChunkAt(0, 0))
	q := p.land.patches[c.At]
	layers := 0
	for b.Loop() {
		p.land.Painted = 0
		q.stale = from(0)
		p.land.paint(q)
		layers += p.land.Painted
	}
	b.ReportMetric(float64(b.Elapsed().Microseconds())/float64(layers), "µs/layer")
}

func BenchmarkReckonChunk(b *testing.B) {
	a := app(b, "Meadows")
	p := a.play
	q := p.land.patches[game.ChunkAt(0, 0)]
	for b.Loop() {
		q.tops[5]++
		p.land.reckon(q)
	}
}

// A second of play in the worst weather, without the drawing.
func BenchmarkUpdateRain(b *testing.B) {
	a := app(b, "Meadows")
	p := a.play
	rain := 0
	for i, s := range a.engine.Spells {
		if s.Name == "Rain" {
			rain = i
		}
	}
	i := 0
	for b.Loop() {
		if i%600 == 0 {
			a.engine.Cast(rain, [3]float64{8, 8, 25}, [3]float64{0, 0, 30}, true)
		}
		p.update()
		i++
	}
}

// An outline is for what is hidden, and only that.
func TestOutlinesOnlyWhatIsHidden(t *testing.T) {
	a := app(t, "Proving ground")
	p := a.play
	w := p.scene.World()
	for y := -100; y <= 100; y++ { // room to stand free, however low the camera
		for x := -100; x <= 100; x++ {
			for z := 17; z < sim.Height; z++ {
				w.Set(x, y, z, sim.Air)
			}
		}
	}
	p.look(time.Minute)
	p.to = [3]float64{0.5, 0.5, 17}
	p.from = p.to
	covered := func() int {
		n := 0
		for _, r := range p.covered(0.5, 0.5, 17, 61, 90, 30, 70, nil) {
			n += r.x1 - r.x0
		}
		return n
	}
	for _, pitch := range []float64{pitchMin, pitch0, 1, pitchMax} {
		for angle := 0.0; angle < 6.3; angle += 0.7 {
			p.cam.angle, p.cam.pitch = angle, pitch
			p.cam.set(a.w, a.h)
			if n := covered(); n != 0 {
				t.Fatalf("in the open at pitch %.1f, angle %.1f: %d pixels are hidden", pitch, angle, n)
			}
		}
	}
	p.cam.angle, p.cam.pitch = 0, pitch0 // looking along -y: what is at +y is in front
	p.cam.set(a.w, a.h)
	wall := func(y int, m sim.Mat) {
		for x := -20; x <= 20; x++ {
			for z := 17; z < 40; z++ {
				w.Set(x, y, z, m)
			}
		}
	}
	wall(-5, sim.Bedrock)
	if n := covered(); n != 0 {
		t.Fatalf("a wall behind hides %d pixels", n)
	}
	wall(-5, sim.Air)
	wall(5, sim.Bedrock)
	p.look(time.Minute)
	if covered() < 61*14 {
		t.Fatalf("a wall in front hides only %d pixels", covered())
	}
	full := covered()
	for _, pitch := range []float64{pitchMin, 0.4, pitch0, 0.6} {
		p.cam.pitch = pitch
		p.cam.set(a.w, a.h)
		if n := covered(); n < full*3/4 {
			t.Errorf("at pitch %.1f a wall one voxel thick hides %d pixels, %d at %.1f", pitch, n, full, pitch0)
		}
	}
	p.land.cut = 18
	if n := covered(); n != 0 {
		t.Fatalf("a wall cut away hides %d pixels", n)
	}
	p.land.cut = sim.Height
	dst := ebiten.NewImage(a.w, a.h)
	p.draw(dst)
}

func BenchmarkCovered(b *testing.B) {
	a := app(b, "Meadows")
	p := a.play
	for b.Loop() {
		p.runs = p.covered(p.to[0], p.to[1], p.to[2], 100, 90, 50, 70, p.runs[:0])
	}
}

// check compares what every chunk on screen shows with what a painter that
// starts from nothing makes of it.
func check(t *testing.T, p *play, when string) {
	t.Helper()
	for range 200 { // time to catch up, with nothing going on
		p.look(4 * time.Millisecond)
	}
	fresh := newTerrain(p.scene.World())
	fresh.cut = p.land.cut
	fresh.update(p.order, time.Minute)
	black, wrong := 0, 0
	for _, c := range p.order {
		a, b := p.land.patches[c.At], fresh.patches[c.At]
		bad := false
		for z := b.low; z <= b.high; z++ {
			has := a.shown>>z&1 != 0 && a.slots[z/secLayers] != nil
			if b.shown>>z&1 != 0 && !has {
				black++
				bad = true
				break
			}
		}
		if bad {
			continue
		}
		wrong += missing(a, b)
	}
	if black > 0 || wrong > 0 {
		t.Errorf("%s: of %d chunks on screen %d miss layers; %d voxels are left out", when, len(p.order), black, wrong)
	}
}

// missing counts the voxels one patch shows and the other leaves out.
// Shades may differ: they depend on chunks off the screen.
func missing(has, want *patch) int {
	n := 0
	for i, b := range want.slots {
		if b == nil {
			continue
		}
		for k := 3; k < len(b.pix); k += 4 {
			l := k/4/slotW/tile*4 + k/4%slotW/(2*tile)
			if want.shown>>(i*secLayers+l)&1 != 0 && b.pix[k] != 0 && has.slots[i].pix[k] == 0 {
				n++
			}
		}
	}
	return n
}

func TestNoChunkStaysBlack(t *testing.T) {
	a := app(t, "Meadows")
	a.opt.Radius = 6
	a.start("Meadows", "7")
	p := a.play
	check(t, p, "at the start")

	p.cam.scale, p.zoom = 2, 2
	p.cam.pitch, p.tilt = pitchMin, pitchMin
	p.cam.set(a.w, a.h)
	check(t, p, "zoomed out")

	for i := range 600 { // fly, with the camera turning
		p.g.Step(map[uint8]game.Input{p.me: {Move: [2]float64{1, 0.3}, Fly: true, Up: i < 40}})
		p.follow()
		p.cam.x, p.cam.y, p.cam.z = p.to[0], p.to[1], p.to[2]
		p.cam.angle += 0.01
		p.cam.set(a.w, a.h)
		p.look(time.Millisecond)
	}
	check(t, p, "after flying")

	// Holes across the borders of chunks.
	x, y := int(p.to[0])&^31, int(p.to[1])&^31
	w := p.scene.World()
	for i := range 4 {
		w.Blast(x+i*32, y+i*11, script.Top(w, x+i*32, y+i*11), 12, sim.Shape{})
	}
	for range 60 {
		p.g.Step(nil)
		p.look(4 * time.Millisecond)
	}
	check(t, p, "after blasts")
}

// Digging on one side of a border shows what was buried on the other.
func TestDiggingAtABorderShowsTheOtherSide(t *testing.T) {
	a := app(t, "Meadows")
	p := a.play
	w := p.scene.World()
	check(t, p, "before")
	for _, x := range []int{31, -32} {
		for y := range 8 {
			for top, z := script.Top(w, x, y+4), 0; z < 7; z++ {
				w.Set(x, y+4, top-z, sim.Air)
			}
		}
	}
	check(t, p, "after digging")
}

// Land that never stops changing must not keep the rest from being painted.
func TestBusyLandDoesNotStarveNew(t *testing.T) {
	a := app(t, "Meadows")
	p := a.play
	p.land = newTerrain(p.scene.World()) // nothing painted yet
	busy := p.order[:4]                  // the nearest
	for range len(p.order) + 5 {
		for _, c := range busy {
			for z := 1; z < 40; z++ {
				p.scene.World().Set(c.X*tile+5, c.Y*tile+5, z, sim.Mat(z&1))
			}
		}
		p.look(0) // time for one chunk only
	}
	for _, c := range p.order {
		if p.land.patches[c.At].painted == 0 {
			t.Fatalf("chunk %v was never painted", c.At)
		}
	}
}

func BenchmarkAddPage(b *testing.B) {
	a := app(b, "Meadows")
	for b.Loop() {
		a.play.land.addPage()
		a.play.land.free = a.play.land.free[:0]
	}
}

// Points float up where they were made and go again.
func TestPointsFloatUp(t *testing.T) {
	a := app(t, "Proving ground")
	p := a.play
	w := p.scene.World()
	spec, err := game.SpecOf(a.engine, "Proving ground")
	if err != nil {
		t.Fatal(err)
	}
	g := gen.World{Spec: spec, Seed: game.LandSeed(7)}
	for _, c := range w.Chunks() {
		for i, b := range g.Built(c.At) {
			for k := range 64 {
				if n := i<<6 | k; b>>k&1 != 0 {
					w.Set(c.X*sim.ChunkSize+n%sim.ChunkSize, c.Y*sim.ChunkSize+n/sim.ChunkSize%sim.ChunkSize, n/sim.ChunkSize/sim.ChunkSize, sim.Air)
				}
			}
		}
	}
	dst, seen := ebiten.NewImage(640, 360), 0
	for range 60 * 5 {
		p.update()
		seen = max(seen, len(p.gains))
		p.draw(dst)
	}
	if seen == 0 || p.scene.Points() == 0 {
		t.Fatalf("%d numbers for %d points", seen, p.scene.Points())
	}
	if len(p.gains) != 0 {
		t.Errorf("%d numbers are still there", len(p.gains))
	}
	if got, want := p.hud.doc.ByID("points").Text, fmt.Sprintf("%d points", p.scene.Points()); got != want {
		t.Errorf("the total reads %q, should be %q", got, want)
	}
}

type manyShelf struct {
	oneShelf
	names []string
}

func (s manyShelf) List() []string { return s.names }

// However many worlds are kept, the whole menu is on the screen and each
// world can be scrolled to.
func TestMenuFitsTheScreen(t *testing.T) {
	a := app(t, "")
	for _, n := range []int{0, 1, 4, 40} {
		s := manyShelf{oneShelf: oneShelf{store.Memory{}}}
		for i := range n {
			s.names = append(s.names, fmt.Sprintf("Meadows %d", i))
		}
		a.opt.Shelf = s
		a.menu.fill()
		for _, size := range [][2]int{{1280, 720}, {1920, 1080}, {800, 1200}, {640, 360}} {
			a.Layout(size[0], size[1])
			a.menu.lay(-1, -1)
			doc := a.menu.doc
			if r := doc.ByID("page").Rect; r.Min.Y < 0 || r.Max.Y > a.h {
				t.Errorf("%d worlds, %v: the page goes from %d to %d of %d", n, size, r.Min.Y, r.Max.Y, a.h)
			}
			kept := doc.ByID("kept")
			if n < 40 {
				continue
			}
			first, last := kept.Children[0], kept.Children[n-1]
			for _, c := range []struct {
				y int
				e *ui.Element
			}{{kept.Rect.Max.Y, last}, {kept.Rect.Min.Y, first}} {
				a.menu.scrollTo(c.y)
				a.menu.lay(-1, -1)
				if !c.e.Rect.In(kept.Rect) {
					t.Errorf("%v: %q at %v isn't in the list at %v", size, c.e.Attr("data-arg"), c.e.Rect, kept.Rect)
				}
				p := c.e.Rect.Min.Add(c.e.Rect.Size().Div(2))
				if e := doc.At(p.X, p.Y); e == nil || e.Closest("data-act") != c.e {
					t.Errorf("%v: %q can't be clicked", size, c.e.Attr("data-arg"))
				}
			}
		}
	}
}

// A new world's kind is picked from a list that opens over the page, wholly
// on the screen, and is started by its own button.
func TestPickWorldFromList(t *testing.T) {
	a := app(t, "")
	m := a.menu
	press := func(e *ui.Element) {
		t.Helper()
		m.lay(-1, -1)
		p := e.Rect.Min.Add(e.Rect.Size().Div(2))
		if at := m.doc.At(p.X, p.Y); at == nil || at.Closest("data-act") != e {
			t.Fatalf("%q can't be clicked at %v", e.Attr("data-arg"), p)
		}
		m.click(p.X, p.Y)
		m.texts()
	}
	kind, list := m.doc.ByID("kind"), m.doc.ByID("kinds")
	for _, size := range [][2]int{{1280, 720}, {800, 1200}, {640, 360}, {640, 250}} {
		a.Layout(size[0], size[1])
		for i, w := range a.engine.Worlds {
			press(kind)
			m.lay(-1, -1)
			if r := list.Rect; !m.open || r.Min.Y < 0 || r.Max.Y > a.h {
				t.Fatalf("%v: open %v, the list is at %v of %d", size, m.open, r, a.h)
			}
			m.doc.ScrollIntoView(list.Children[i])
			press(list.Children[i])
			if m.open || m.doc.ByID("kindname").Text != w.Name {
				t.Fatalf("%v: %q shown after picking %q, open %v", size, m.doc.ByID("kindname").Text, w.Name, m.open)
			}
		}
	}
	press(kind)
	m.lay(-1, -1)
	m.click(1, 1) // beside the list: closes it, nothing else
	if m.open || a.play != nil {
		t.Fatal("a click beside the list should only close it")
	}
	m.step(-len(a.engine.Worlds))
	m.step(1)
	want := a.engine.Worlds[1].Name
	press(m.doc.ByID("start"))
	if a.play == nil || a.play.g.Meta.World != want {
		t.Fatalf("Start didn't start %s", want)
	}
}

// What the graphics card has of the land for the view through the player's eyes
// follows the world, and the other view hears of changes made meanwhile.
func TestEyesFollowTheWorld(t *testing.T) {
	dst := ebiten.NewImage(640, 360)
	a := app(t, "Proving ground")
	p := a.play
	p.peek(true)
	if !p.eyes() {
		t.Fatal(a.notes)
	}
	a.Draw(dst) // before anything was sent
	w, e := p.scene.World(), p.eye
	some := func(x, y, z int) bool {
		s := &e.slots[(y>>5&15)*16+x>>5&15]
		return s.c == w.Chunk(sim.ChunkOf(x, y)) && s.some[4*((y&31/8)*8+x&31/8+z/32*4)+z/8%4] != 0
	}
	send := func(x float64) { e.send(w, p.land, x, 0, time.Minute) }
	send(0)
	if !some(3, 3, 0) || some(3, 3, 60) {
		t.Fatal("the ground should be there, and nothing in the sky")
	}
	for i := range w.Rules.Materials {
		if m := &w.Rules.Materials[i]; (m.Kind == sim.Empty) != (e.number[i][0] == 0) {
			t.Errorf("%s has number %d in the palette", m.Name, e.number[i][0])
		}
	}
	stone := sim.Mat(slices.IndexFunc(w.Rules.Materials, func(m sim.Material) bool { return m.Name == "stone" }))
	q := p.land.patches[sim.ChunkOf(3, 3)]
	q.stale = 0
	w.Set(3, 3, 60, stone)
	send(0)
	if !some(3, 3, 60) || q.stale>>60&1 == 0 {
		t.Error("a new voxel in the sky wasn't noticed by both views")
	}
	w.Set(3, 3, 60, sim.Air)
	send(0)
	if some(3, 3, 60) {
		t.Error("a voxel taken away is still there")
	}
	send(16 * tile) // the same places in the texture, for land that isn't loaded
	for i := range e.slots {
		if s := &e.slots[i]; s.c == nil && s.some != [len(s.some)]byte{} {
			t.Fatal("land out of range is still shown")
		}
	}
	a.reload()
	if a.play.eyes() {
		t.Error("reading the rules again should go back to the usual view")
	}
	a.Draw(dst)
}

// The shadow lies straight below the player on whatever is there, and has a mark
// in the air, a bright one when something hides it.
func TestShadowShowsWhatIsBelow(t *testing.T) {
	a := app(t, "Proving ground")
	p := a.play
	w := p.scene.World()
	for y := -30; y <= 30; y++ {
		for x := -30; x <= 30; x++ {
			for z := 17; z < sim.Height; z++ {
				w.Set(x, y, z, sim.Air)
			}
		}
	}
	p.cam.angle, p.cam.pitch = 0, pitch0 // what is at +y is in front
	p.cam.set(a.w, a.h)
	at := func(foot float64) map[[2]int]int {
		p.to = [3]float64{0.5, 0.5, foot}
		p.from = p.to
		p.look(time.Minute)
		p.findShadows()
		out := map[[2]int]int{}
		for _, s := range p.spots {
			out[[2]int{s.x, s.y}] = s.z
		}
		return out
	}
	for _, foot := range []float64{17, 30, 55, 90} {
		s := at(foot)
		if len(s) < 9 || s[[2]int{0, 0}] != 16 || s[[2]int{2, 0}] != 16 {
			t.Errorf("feet at %v: the shadow is on %v", foot, s)
		}
	}
	if at(17); len(p.marks) != 0 {
		t.Error("on the ground it needs no mark")
	}
	if at(40); len(p.marks) != 1 || p.marks[0].a == 1 || p.marks[0].z != 16 {
		t.Errorf("in the open the marks are %v", p.marks)
	}
	w.Set(1, 0, 20, sim.Bedrock) // it lies on what is highest, but not above the feet
	if s := at(40); s[[2]int{1, 0}] != 20 || s[[2]int{0, 0}] != 16 {
		t.Errorf("over a step the shadow is on %v", s)
	}
	if s := at(19); s[[2]int{1, 0}] != 16 {
		t.Errorf("below a ledge the shadow is on %v", s)
	}
	w.Set(1, 0, 20, sim.Air)
	for x := -10; x <= 10; x++ {
		for z := 17; z < 30; z++ {
			w.Set(x, 6, z, sim.Bedrock)
		}
	}
	if at(40); len(p.marks) != 1 || p.marks[0].a != 1 {
		t.Errorf("behind a wall the marks are %v", p.marks)
	}
	a.Draw(ebiten.NewImage(640, 360))
}

// A piece of a building that comes loose looks as it did when it stood: its
// voxels have the colours they had as land.
func TestFallingPiecesKeepTheirLight(t *testing.T) {
	a := app(t, "Proving ground")
	p := a.play
	w := p.scene.World()
	stone := sim.Mat(slices.IndexFunc(w.Rules.Materials, func(m sim.Material) bool { return m.Name == "stone" }))
	// A house without a floor, in the air, with a wall inside.
	in := func(x, y, z int) bool {
		return x >= 4 && x < 16 && y >= 4 && y < 14 && z >= 45 && z < 58 && (x == 4 || x == 15 || y == 4 || y == 13 || z == 57 || x == 9)
	}
	var all []sim.Debris
	for z := 45; z < 58; z++ {
		for y := range tile {
			for x := range tile {
				if in(x, y, z) {
					w.Set(x, y, z, stone)
					all = append(all, sim.Debris{X: int64(x)<<16 + 1<<15, Y: int64(y)<<16 + 1<<15, Z: int64(z)<<16 + 1<<15, Cell: w.Get(x, y, z)})
				}
			}
		}
	}
	p.look(time.Minute)
	q := p.land.patches[sim.ChunkOf(4, 4)]
	was := map[int][2][3]byte{}
	for i, d := range all {
		x, y, z := int(d.X>>16), int(d.Y>>16), int(d.Z>>16)
		l := z % secLayers
		at := 4 * ((l/4*tile+y)*slotW + l%4*2*tile + x)
		pix := q.slots[z/secLayers].pix
		if pix[at+3] != 0 { // else it is inside
			was[i] = [2][3]byte{[3]byte(pix[at:]), [3]byte(pix[at+4*tile:])}
		}
	}
	for _, d := range all {
		w.Set(int(d.X>>16), int(d.Y>>16), int(d.Z>>16), sim.Air)
	}
	p.look(time.Minute)
	lights, bad := map[[3]byte]bool{}, 0
	for i, c := range p.aloft.light(p.land, all) {
		if o, ok := was[i]; ok {
			lights[o[0]] = true
			for k := range 3 {
				if int32(o[0][k]) != c.side[k] || int32(o[1][k]) != c.top[k] {
					bad++
					break
				}
			}
		}
	}
	if len(was) < 400 || len(lights) < 8 {
		t.Fatalf("only %d voxels in %d colours to compare", len(was), len(lights))
	}
	if bad > 0 {
		t.Errorf("%d of %d voxels changed colour as they came loose", bad, len(was))
	}
}

// What the player looks at in first person is what is aimed at, and is in the
// middle of the picture. Spells are cast there, and can be drawn.
func TestCastThroughTheEyes(t *testing.T) {
	dst := ebiten.NewImage(640, 360)
	a := app(t, "Proving ground")
	p := a.play
	p.peek(true)
	w := p.scene.World()
	kind := func(k sim.Kind) sim.Mat {
		return sim.Mat(slices.IndexFunc(w.Rules.Materials, func(m sim.Material) bool { return m.Kind == k && m.Alpha > 0 }))
	}
	eye := p.sight(p.turn, 0).at
	for _, turn := range []float64{0, 1, 2.5, 4} {
		p.turn, p.eye.pitch = turn, -0.1
		s := p.sight(turn, -0.1)
		var far [3]int
		for i := range far {
			far[i] = int(math.Floor(eye[i] + 20*s.ahead[i]))
		}
		was := w.Get(far[0], far[1], far[2]).Mat()
		w.Set(far[0], far[1], far[2], kind(sim.Solid))
		at, ok := p.gaze()
		if want := [3]float64{float64(far[0]) + 0.5, float64(far[1]) + 0.5, float64(far[2]) + 0.5}; !ok || at != want {
			t.Errorf("turned %v: aimed at %v, %v, not %v", turn, at, ok, want)
		}
		if x, y, d := s.project(at[0], at[1], at[2]); math.Abs(x-320) > 20 || math.Abs(y-180) > 20 || d < 18 || d > 22 {
			t.Errorf("turned %v: what is aimed at is at %v, %v, %v ahead", turn, x, y, d)
		}
		w.Set(int(math.Floor(eye[0])), int(math.Floor(eye[1])), int(math.Floor(eye[2])), kind(sim.Liquid))
		if in, _ := p.gaze(); in != at {
			t.Errorf("turned %v: under water it aims at %v, not %v", turn, in, at)
		}
		w.Set(int(math.Floor(eye[0])), int(math.Floor(eye[1])), int(math.Floor(eye[2])), sim.Air)
		w.Set(far[0], far[1], far[2], was)
	}
	p.eye.pitch = 1.2
	if _, ok := p.gaze(); ok {
		t.Error("there is nothing in the sky to aim at")
	}
	p.eye.pitch = -0.3
	p.aim, p.aimed = p.gaze()
	p.g.Step(map[uint8]game.Input{p.me: {Pick: spellOf(a.engine, "Fireball"), Aim: p.aim, Cast: true}})
	p.follow()
	if len(p.scene.Shots()) == 0 {
		t.Fatal("no fireball")
	}
	a.Draw(dst)
	if len(p.eye.cubes) < 20 || len(p.eye.lamps) == 0 {
		t.Errorf("the fireball is %d voxels and %d lights", len(p.eye.cubes), len(p.eye.lamps))
	}
	hit := false
	for range 90 {
		p.g.Step(map[uint8]game.Input{p.me: {}})
		p.follow()
		p.events()
		p.eye.send(w, p.land, p.to[0], p.to[1], time.Minute)
		a.Draw(dst)
		hit = hit || len(p.scene.Flying()) > 0
	}
	if !hit {
		t.Error("the fireball threw nothing about")
	}
	for name, s := range a.models.sprites {
		if len(p.eye.modelBits(s)) == 0 {
			t.Errorf("nothing of the model %s can be seen", name)
		}
	}
}

func TestDestructionMode(t *testing.T) {
	a := app(t, "")
	a.opt.Mode = game.Destruction
	a.start("Meadows", "7")
	p := a.play
	dst := ebiten.NewImage(640, 360)
	a.Draw(dst)
	spells := a.engine.Spells
	if n := spells[p.pick].Name; n != "Fireball" || len(p.goals()) < 3 || len(p.banners) != 1 {
		t.Fatalf("it starts with %s, goals %v, banners %v", n, p.goals(), p.banners)
	}
	all := make([]int, len(spells))
	for i := range all {
		all[i] = i
	}
	for _, want := range []string{"Water", "Fireball", "Water"} { // the wheel skips the rest
		if p.pick = p.step(all, p.pick, 1); spells[p.pick].Name != want {
			t.Fatalf("%s is next, not %s", spells[p.pick].Name, want)
		}
	}
	for i := range spells {
		if !p.has(i) && p.locked(i) == "" {
			t.Errorf("nothing says how to get %s", spells[i].Name)
		}
	}
	p.cheer(game.Event{Kind: game.Soar})
	p.cheer(game.Event{Kind: game.Win, Name: "Black hole"})
	for len(p.banners) > 0 {
		p.update()
		if p.ticks%20 == 0 {
			a.Draw(dst)
		}
	}
	a.reload()
	if a.play.g.Meta.Mode != game.Destruction || !a.play.has(a.play.pick) {
		t.Error("reading the rules again changed the mode")
	}
	for _, c := range [][3]string{{"Meadows", "", "7"}, {"Proving ground", "destruction", "a-b"}} {
		name := c[0] + " " + c[2]
		if c[1] != "" {
			name = c[0] + " (" + c[1] + ") " + c[2]
		}
		if w, m, s := split(name); w != c[0] || m != c[1] || s != c[2] {
			t.Errorf("%q is %q, %q, %q", name, w, m, s)
		}
	}
}

// The wizard has a laugh for towns and one for towers, whole and neither
// silent nor clipped away.
func TestWizardGloats(t *testing.T) {
	for _, tower := range []bool{false, true} {
		name := gloat(tower)
		b := render(name)
		if secs := float64(len(b)) / 8 / sampleRate; secs < 2.5 || secs > 3.38 { // render stops at 3.41
			t.Errorf("%s takes %.2f s", name, secs)
		}
		most := 0.0
		for i := 0; i+4 <= len(b); i += 4 {
			most = max(most, math.Abs(float64(math.Float32frombits(binary.LittleEndian.Uint32(b[i:])))))
		}
		if most < 0.1 || most > 1 {
			t.Errorf("%s is %.2f loud", name, most)
		}
	}
	a := app(t, "")
	a.snd.muted = false
	for _, mode := range []string{game.Free, game.Destruction} {
		a.opt.Mode = mode
		a.start("Meadows", "7")
		p := a.play
		for _, tower := range []bool{false, true} {
			s := p.scene.Land().Nearest(0, 0, func(s *gen.Site) bool { return s.Holds == tower })
			clear(a.snd.last)
			n := len(p.banners)
			p.cheer(game.Event{Kind: game.Fell, Name: s.Name, X: float64(s.X), Y: float64(s.Y)})
			if a.snd.last[gloat(tower)].IsZero() || !a.snd.last[gloat(!tower)].IsZero() {
				t.Errorf("mode %q: wrong laugh for a %s", mode, s.Name)
			}
			if (len(p.banners) > n) != (mode == game.Destruction) {
				t.Errorf("mode %q: %d banners", mode, len(p.banners)-n)
			}
		}
	}
}
