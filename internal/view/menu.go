package view

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/spocari/ui"

	"cinderbox/internal/game"
)

const menuMarkup = `
<div id="page">
	<div id="title"></div>
	<div id="kept"></div>
	<div class="head dim">New world</div>
	<div id="how"><div id="mode" class="line box" data-act="mode"></div><div id="seed" class="line box" data-act="random"></div></div>
	<div id="kind" class="line box row" data-act="kinds"><div id="kindname"></div><div id="kindhint" class="dim"></div></div>
	<div id="start" class="line box lit" data-act="new">Start</div>
	<div id="mute" class="line box" data-act="mute"></div>
	<div id="kinds"></div>
</div>`

const menuCSS = style + `
#page { position: absolute; left: 50%; top: 50%; translate: -50% -50%; width: 460px; display: flex; flex-direction: column; gap: 5px; }
#title { height: 44px; pointer-events: none; }
#kept { display: flex; flex-direction: column; gap: 4px; }
#kept { overflow-y: auto; scrollbar-color: #ffd666 #161b26; scrollbar-width: 5px; }
#kept.long { padding: 0 9px 0 0; }
#how { display: flex; gap: 5px; }
#mode { width: 185px; }
#seed { width: 270px; }
#kindhint { padding: 0 16px 0 0; }
#kinds { position: absolute; z-index: 1; display: none; flex-direction: column; width: 460px; background: #161b26; border: 1px solid var(--lit); overflow-y: auto; scrollbar-color: #ffd666 #161b26; }
#kinds.open { display: flex; }
.kind { padding: 6px 8px; color: var(--text); }
.kind:hover { background: #2b3444; color: #ffffff; }
.kind.picked { background: #3a3420; }
.head { padding: 6px 2px 0 2px; }
.line { padding: 6px 9px; color: var(--text); }
#start { color: var(--lit); text-align: center; }
.line:hover { border: 1px solid var(--lit); color: #ffffff; }
.row { display: flex; justify-content: space-between; }
.none { display: none; }`

type menu struct {
	a    *App
	doc  *ui.Document
	seed string
	drag bool   // the kept worlds' scrollbar is held
	kind string // the world picked for a new one
	open bool   // the list to pick it from is open
}

func newMenu(a *App) (*menu, error) {
	doc, err := ui.NewDocument(menuMarkup, menuCSS)
	if err != nil {
		return nil, err
	}
	m := &menu{a: a, doc: doc}
	doc.ByID("title").Paint = func(dst *ebiten.Image, r image.Rectangle) {
		const s = "CINDERBOX"
		x := r.Min.X + (r.Dx()-3*ui.TextWidth(s))/2
		ui.DrawTextScaled(dst, s, x+2, r.Min.Y+4, 3, color.NRGBA{120, 40, 20, 255})
		ui.DrawTextScaled(dst, s, x, r.Min.Y+2, 3, color.NRGBA{255, 160, 60, 255})
	}
	doc.ByID("kind").Paint = func(dst *ebiten.Image, r image.Rectangle) {
		for i := range 5 { // an arrow, pointing down
			y := float32(r.Min.Y + r.Dy()/2 - 2 + i)
			vector.FillRect(dst, float32(r.Max.X-10+i), y, float32(9-2*i), 1, color.NRGBA{255, 214, 102, 255}, false)
		}
	}
	m.fill()
	return m, nil
}

func line(text, hint, act, arg string, classes ...string) *ui.Element {
	e := ui.New("div", append(classes, "row")...)
	e.Attrs = map[string]string{"data-act": act, "data-arg": arg}
	a, b := ui.New("div"), ui.New("div", "dim")
	a.Text, b.Text = text, hint
	return e.Append(a, b)
}

// fill lists the worlds.
func (m *menu) fill() {
	kept := m.doc.ByID("kept")
	kept.Clear()
	kept.ScrollY, m.drag = 0, false
	for i, n := range m.a.opt.Shelf.List() {
		world, mode, seed := split(n)
		hint := "seed " + ui.Truncate(seed, 110)
		if mode != game.Free {
			hint = title(mode) + ", " + hint
		}
		if i == 0 {
			world = "Go on: " + world
		}
		kept.Append(line(world, hint, "open", n, "line", "box"))
	}
	kinds := m.doc.ByID("kinds")
	kinds.Clear()
	for _, w := range m.a.engine.Worlds {
		kinds.Append(line(w.Name, ui.Truncate(w.Hint, hintWide), "pick", w.Name, "kind"))
	}
	m.show(false)
	m.texts()
	m.lay(-1, -1)
}

// lay lays the page out. The kept worlds get the height that the rest of the
// page leaves on the screen, and scroll within it.
func (m *menu) lay(x, y int) {
	m.doc.Update(m.a.w, m.a.h, x, y)
	kept := m.doc.ByID("kept")
	rest := m.doc.ByID("page").Rect.Dy() - kept.Rect.Dy()
	high := fmt.Sprintf("%dpx", max(rowHigh, m.a.h-2*edge-rest))
	if kept.Inline["max-height"] != high {
		kept.SetStyle("max-height", high)
		m.doc.Update(m.a.w, m.a.h, x, y)
	}
	if long := kept.ScrollMax() > 0; long != kept.HasClass("long") {
		kept.SetClass("long", long) // makes room for the scrollbar
		m.doc.Update(m.a.w, m.a.h, x, y)
	}
	if m.open {
		m.place(x, y)
	}
}

// place puts the open list of worlds under its box, or above it if there is
// more room there. A list longer than the room scrolls.
func (m *menu) place(x, y int) {
	box, list := m.doc.ByID("kind").Rect, m.doc.ByID("kinds")
	long := list.Rect.Dy() + int(math.Ceil(list.ScrollMax()))
	top, room := box.Max.Y, m.a.h-edge-box.Max.Y
	if above := box.Min.Y - edge; room < long && room < above {
		top, room = box.Min.Y-min(long, above), above
	}
	list.SetStyle("left", fmt.Sprintf("%dpx", box.Min.X))
	list.SetStyle("top", fmt.Sprintf("%dpx", top))
	list.SetStyle("max-height", fmt.Sprintf("%dpx", max(rowHigh, room)))
	m.doc.Update(m.a.w, m.a.h, x, y)
}

// show opens or closes the list of worlds to pick from.
func (m *menu) show(open bool) {
	m.open = open
	m.doc.ByID("kinds").SetClass("open", open)
}

// picked is the place of the picked world in the list: the first
// until one is picked, or if the rules no longer have it.
func (m *menu) picked() int {
	return max(0, slices.IndexFunc(m.doc.ByID("kinds").Children, func(e *ui.Element) bool {
		return e.Attr("data-arg") == m.kind
	}))
}

// keys goes through the open list by wheel and keys.
func (m *menu) keys(x, y int) {
	if _, w := ebiten.Wheel(); w != 0 {
		m.doc.Scroll(x, y, -w*rowHigh)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) {
		m.step(1)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) {
		m.step(-1)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		m.show(false)
	}
}

// step picks a world further down the list, or up.
func (m *menu) step(d int) {
	all := m.doc.ByID("kinds").Children
	if len(all) == 0 {
		return
	}
	e := all[max(0, min(m.picked()+d, len(all)-1))]
	m.kind = e.Attr("data-arg")
	m.doc.ScrollIntoView(e)
}

const (
	edge     = 8   // free above and below the page
	rowHigh  = 31  // a world in the list and the gap after it
	hintWide = 300 // what is said of a world, at most
)

// scroll moves the list of kept worlds, by wheel, keys or its scrollbar. It
// reports whether the cursor is busy with the scrollbar.
func (m *menu) scroll(x, y int) bool {
	kept := m.doc.ByID("kept")
	if _, w := ebiten.Wheel(); w != 0 {
		m.scrollBy(-w * rowHigh)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) {
		m.scrollBy(rowHigh)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) {
		m.scrollBy(-rowHigh)
	}
	r := kept.Rect
	bar := image.Rect(r.Max.X-9, r.Min.Y, r.Max.X, r.Max.Y)
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		m.drag = kept.ScrollMax() > 0 && image.Pt(x, y).In(bar)
	}
	m.drag = m.drag && ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
	if m.drag {
		m.scrollTo(y)
	}
	return m.drag
}

func (m *menu) scrollBy(d float64) {
	kept := m.doc.ByID("kept")
	kept.ScrollY = max(0, min(kept.ScrollY+d, kept.ScrollMax()))
}

// scrollTo brings the middle of the scrollbar's thumb to a height on the screen.
func (m *menu) scrollTo(y int) {
	kept := m.doc.ByID("kept")
	view := float64(kept.Rect.Dy())
	thumb := view * view / (view + kept.ScrollMax())
	kept.ScrollY = 0
	m.scrollBy((float64(y-kept.Rect.Min.Y) - thumb/2) / max(1, view-thumb) * kept.ScrollMax())
}

func (m *menu) texts() {
	s := "Seed: any (type one)"
	if m.seed != "" {
		s = "Seed: " + m.seed
	}
	if m.a.ticks/30%2 == 0 {
		s += "_"
	}
	m.doc.ByID("seed").Text = s
	m.doc.ByID("mode").Text = "Mode: Free play"
	if m.a.opt.Mode != game.Free {
		m.doc.ByID("mode").Text = "Mode: " + title(m.a.opt.Mode)
	}
	for i, e := range m.doc.ByID("kinds").Children {
		on := i == m.picked()
		e.SetClass("picked", on)
		if on {
			m.doc.ByID("kindname").Text = e.Children[0].Text
			m.doc.ByID("kindhint").Text = e.Children[1].Text
		}
	}
	m.doc.ByID("mute").Text = "Sound: on"
	if m.a.snd.muted {
		m.doc.ByID("mute").Text = "Sound: off"
	}
}

func (m *menu) update() {
	m.a.snd.music(false)
	for _, r := range ebiten.AppendInputChars(nil) {
		if (r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') && len(m.seed) < 20 {
			m.seed += string(r)
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyBackspace) && m.seed != "" {
		m.seed = m.seed[:len(m.seed)-1]
	}
	m.texts()
	x, y := ebiten.CursorPosition()
	m.lay(x, y)
	if m.open {
		m.keys(x, y)
	} else if m.scroll(x, y) {
		return
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		m.click(x, y)
	}
}

// click does what is under the cursor. With the list of worlds open, a click
// anywhere else only closes it.
func (m *menu) click(x, y int) {
	e := m.doc.At(x, y)
	if e != nil {
		e = e.Closest("data-act")
	}
	if m.open {
		m.show(false)
		if e == nil || e.Attr("data-act") != "pick" {
			return
		}
	}
	if e == nil {
		return
	}
	m.a.snd.click()
	switch arg := e.Attr("data-arg"); e.Attr("data-act") {
	case "open":
		m.a.open(arg)
	case "kinds":
		m.show(true)
		m.lay(x, y)
		m.step(0) // brings the picked one into view
	case "pick":
		m.kind = arg
	case "new":
		if all := m.doc.ByID("kinds").Children; len(all) > 0 {
			m.a.start(all[m.picked()].Attr("data-arg"), m.seed)
		}
	case "random":
		m.seed = ""
	case "mode":
		all := modes(m.a.engine)
		m.a.opt.Mode = all[(slices.Index(all, m.a.opt.Mode)+1)%len(all)]
	case "mute":
		m.a.snd.mute(!m.a.snd.muted)
	}
}

func (m *menu) draw(dst *ebiten.Image) {
	dst.Fill(sky)
	x, y := ebiten.CursorPosition()
	m.lay(-1, -1)
	m.lay(x, y)
	m.doc.Draw(dst)
	m.doc.DrawTop(dst)
}
