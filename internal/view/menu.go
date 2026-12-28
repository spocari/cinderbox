package view

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/spocari/ui"
)

const menuMarkup = `
<div id="page">
	<div id="title"></div>
	<div id="kept"></div>
	<div class="head dim">New world</div>
	<div id="seed" class="line box" data-act="random"></div>
	<div id="kinds"></div>
	<div id="mute" class="line box" data-act="mute"></div>
</div>`

const menuCSS = style + `
#page { position: absolute; left: 50%; top: 50%; translate: -50% -50%; width: 460px; display: flex; flex-direction: column; gap: 5px; }
#title { height: 44px; pointer-events: none; }
#kept, #kinds { display: flex; flex-direction: column; gap: 4px; }
.head { padding: 6px 2px 0 2px; }
.line { padding: 6px 9px; color: var(--text); }
.line:hover { border: 1px solid var(--lit); color: #ffffff; }
.row { display: flex; justify-content: space-between; }
.none { display: none; }`

type menu struct {
	a    *App
	doc  *ui.Document
	seed string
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
	m.fill()
	return m, nil
}

func line(text, hint, act, arg string) *ui.Element {
	e := ui.New("div", "line", "box", "row")
	e.Attrs = map[string]string{"data-act": act, "data-arg": arg}
	a, b := ui.New("div"), ui.New("div", "dim")
	a.Text, b.Text = text, hint
	return e.Append(a, b)
}

// fill lists the worlds.
func (m *menu) fill() {
	kept := m.doc.ByID("kept")
	kept.Clear()
	for i, n := range m.a.opt.Shelf.List() {
		if i == 4 {
			break
		}
		world, seed := split(n)
		if i == 0 {
			world = "Go on: " + world
		}
		kept.Append(line(world, "seed "+ui.Truncate(seed, 110), "open", n))
	}
	kinds := m.doc.ByID("kinds")
	kinds.Clear()
	for _, w := range m.a.engine.Worlds {
		kinds.Append(line(w.Name, ui.Truncate(w.Hint, 320), "new", w.Name))
	}
	m.texts()
	m.doc.Update(m.a.w, m.a.h, -1, -1)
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
	m.doc.Update(m.a.w, m.a.h, x, y)
	if !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return
	}
	e := m.doc.At(x, y)
	if e != nil {
		e = e.Closest("data-act")
	}
	if e == nil {
		return
	}
	m.a.snd.click()
	switch arg := e.Attr("data-arg"); e.Attr("data-act") {
	case "open":
		m.a.open(arg)
	case "new":
		m.a.start(arg, m.seed)
	case "random":
		m.seed = ""
	case "mute":
		m.a.snd.mute(!m.a.snd.muted)
	}
}

func (m *menu) draw(dst *ebiten.Image) {
	dst.Fill(sky)
	m.doc.Update(m.a.w, m.a.h, -1, -1)
	x, y := ebiten.CursorPosition()
	m.doc.Update(m.a.w, m.a.h, x, y)
	m.doc.Draw(dst)
	m.doc.DrawTop(dst)
}
