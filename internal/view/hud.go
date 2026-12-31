package view

import (
	"fmt"
	"image"
	"image/color"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/spocari/ui"

	"cinderbox/internal/script"
	"cinderbox/internal/sim"
)

// The look of all boxes.
const style = `
:root { --box: #161b26e6; --line: #3a4556; --lit: #ffd666; --text: #dfe6ef; --dim: #9aa7b8; }
.box { background: var(--box); border: 1px solid var(--line); }
.dim { color: var(--dim); }
.lit { color: var(--lit); }
`

const hudMarkup = `
<div id="bars"></div>
<div id="what"><div id="name" class="lit"></div><div id="hint" class="dim"></div></div>
<div id="stats" class="box"></div>
<div id="score"><div id="points" class="box lit"></div><div id="goals" class="box"></div></div>
<div id="keys" class="dim">
	<div>WASD walk, Space jump, F fly, left button casts</div>
	<div>Wheel, 1-0 or a click picks a spell, X the other row</div>
	<div>Right drag turns and tilts the camera,</div>
	<div>or Q E and R V; C puts it back</div>
	<div>- = zoom, [ ] cut, G first person, Esc menu</div>
</div>`

const hudCSS = style + `
#bars { position: absolute; left: 50%; bottom: 4px; translate: -50% 0; display: flex; flex-direction: column; gap: 2px; }
.bar { display: flex; gap: 2px; }
.slot { width: 28px; height: 28px; padding: 2px; background: var(--box); border: 1px solid var(--line); }
.slot:hover { border: 1px solid #ffffff; }
.on { border: 1px solid var(--lit); background: #3a3420; }
#what { position: absolute; left: 50%; bottom: 72px; translate: -50% 0; display: flex; gap: 10px; pointer-events: none; }
#keys { position: absolute; left: 6px; top: 6px; pointer-events: none; }
#stats { position: absolute; left: 6px; top: 81px; padding: 6px; color: var(--text); pointer-events: none; }
#score { position: absolute; right: 6px; top: 6px; display: flex; flex-direction: column; align-items: end; gap: 3px; pointer-events: none; }
#points { padding: 3px 8px; pointer-events: none; }
#goals { padding: 3px 8px; display: flex; flex-direction: column; gap: 2px; pointer-events: none; }
.goal { display: flex; justify-content: end; gap: 6px; color: var(--text); }
.arrow { width: 14px; height: 13px; }
.off { display: none; }`

type hud struct {
	p     *play
	doc   *ui.Document
	slots []*ui.Element
	icons []*ebiten.Image
	rows  []*ui.Element
	help  int // ticks the keys are still shown
}

func newHUD(p *play) (*hud, error) {
	doc, err := ui.NewDocument(hudMarkup, hudCSS)
	if err != nil {
		return nil, err
	}
	h := &hud{p: p, doc: doc, help: 60 * 30}
	bars := doc.ByID("bars")
	rows := rows(p.a.engine.Spells)
	place := map[int]int{} // of a spell in its row
	h.rows = make([]*ui.Element, len(rows))
	for i := range rows { // the first row lowest
		k := len(rows) - 1 - i
		h.rows[k] = ui.New("div", "bar")
		bars.Append(h.rows[k])
		for n, s := range rows[k] {
			place[s] = n
		}
	}
	for i, s := range p.a.engine.Spells {
		e := ui.New("div", "slot")
		e.Data = i
		img := icon(&s)
		h.icons = append(h.icons, img)
		num := ""
		if n := place[i]; n < 10 {
			num = fmt.Sprint((n + 1) % 10)
		}
		e.Paint = func(dst *ebiten.Image, r image.Rectangle) {
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Scale(2, 2)
			op.GeoM.Translate(float64(r.Min.X), float64(r.Min.Y))
			if !p.has(i) {
				op.ColorScale.Scale(0.13, 0.15, 0.2, 1) // its shape, no more
				dst.DrawImage(img, op)
				ui.DrawText(dst, "?", r.Min.X+8, r.Min.Y+5, color.NRGBA{120, 134, 154, 255})
				return
			}
			dst.DrawImage(img, op)
			if num != "" && p.pick < len(p.a.engine.Spells) && s.Row == p.a.engine.Spells[p.pick].Row {
				ui.DrawText(dst, num, r.Max.X-7, r.Min.Y+13, color.NRGBA{0, 0, 0, 255})
				ui.DrawText(dst, num, r.Max.X-8, r.Min.Y+12, color.NRGBA{255, 255, 255, 255})
			}
		}
		h.slots = append(h.slots, e)
		for k, r := range rows {
			if slices.Contains(r, i) {
				h.rows[k].Append(e)
			}
		}
	}
	h.fill()
	doc.Update(p.a.w, p.a.h, -1, -1)
	return h, nil
}

// rows gives the spells of each row of the bar, by number.
func rows(all []script.Spell) [][]int {
	var r [][]int
	for n := 0; n < 8; n++ {
		var row []int
		for i := range all {
			if min(max(all[i].Row, 0), 7) == n {
				row = append(row, i)
			}
		}
		if row != nil {
			r = append(r, row)
		}
	}
	return r
}

// icon is a spell's picture, from the letters in its script.
func icon(s *script.Spell) *ebiten.Image {
	const n = 12
	pix := make([]byte, 4*n*n)
	for y, row := range s.Icon[:min(n, len(s.Icon))] {
		for x := range min(n, len(row)) {
			c, err := script.Color(s.Colors[row[x:x+1]])
			if err != nil {
				continue
			}
			copy(pix[4*(y*n+x):], []byte{byte(c >> 16), byte(c >> 8), byte(c), 255})
		}
	}
	img := ebiten.NewImage(n, n)
	img.WritePixels(pix)
	return img
}

// helps reports whether the keys are shown. They are those of the usual view.
func (h *hud) helps() bool { return h.help > 0 && !h.p.eyes() }

// fill sets the texts.
func (h *hud) fill() {
	p := h.p
	show := p.pick
	if e := h.doc.Hover(); e != nil {
		if i, ok := e.Data.(int); ok {
			show = i
		}
	}
	for i, e := range h.slots {
		e.SetClass("on", i == p.pick)
	}
	if show < len(p.a.engine.Spells) {
		s := &p.a.engine.Spells[show]
		h.doc.ByID("name").Text = s.Name
		h.doc.ByID("hint").Text = s.Hint
		if !p.has(show) {
			h.doc.ByID("hint").Text = p.locked(show)
		}
	}
	if p.ticks%15 == 0 {
		list, all := h.doc.ByID("goals"), p.goals()
		list.Clear()
		list.SetClass("off", len(all) == 0)
		for _, g := range all {
			t, a := ui.New("div"), ui.New("div", "arrow")
			t.Text = g.text
			if g.ok {
				a.Paint = func(dst *ebiten.Image, r image.Rectangle) { p.arrow(dst, r, g.dx, g.dy) }
			}
			list.Append(ui.New("div", "goal").Append(t, a))
		}
	}
	h.doc.ByID("points").Text = fmt.Sprintf("%d points", p.scene.Points())
	h.doc.ByID("keys").SetClass("off", !h.helps())
	st := h.doc.ByID("stats")
	st.SetClass("off", !p.stats)
	if p.stats && p.ticks%15 == 0 {
		w := p.scene.World()
		at := p.player()
		rows := []string{
			fmt.Sprintf("%.0f fps, %.0f ticks", ebiten.ActualFPS(), ebiten.ActualTPS()),
			fmt.Sprintf("step %.1f ms, draw %.1f ms", p.simMS, p.drawMS),
			fmt.Sprintf("%d voxels looked at, %d flying", w.Stepped, len(p.scene.Flying())),
			fmt.Sprintf("%d chunks, %d on screen", len(w.Chunks()), len(p.parts)),
			fmt.Sprintf("at %.0f, %.0f, %.0f", at.X, at.Y, at.Z),
			fmt.Sprintf("seed %d", w.Seed),
		}
		if p.land.cut < sim.Height {
			rows = append(rows, fmt.Sprintf("cut at %d", p.land.cut))
		}
		st.Clear()
		for _, r := range rows {
			e := ui.New("div")
			e.Text = r
			st.Append(e)
		}
	}
}

// update reports whether the cursor, at x and y, is on something of the HUD's.
func (h *hud) update(x, y int) bool {
	if h.helps() {
		h.help--
	}
	h.fill()
	h.doc.Update(h.p.a.w, h.p.a.h, x, y)
	e := h.doc.At(x, y)
	if e == nil {
		return false
	}
	i, ok := e.Data.(int)
	if ok && h.p.has(i) && inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		h.p.pick = i
		h.p.a.snd.click()
	}
	return ok
}

func (h *hud) draw(dst *ebiten.Image) {
	r := h.doc.ByID("what").Rect
	if !r.Empty() {
		vector.FillRect(dst, float32(r.Min.X-6), float32(r.Min.Y-3), float32(r.Dx()+12), float32(r.Dy()+6), color.NRGBA{16, 20, 28, 170}, false)
	}
	if h.helps() {
		k := h.doc.ByID("keys").Rect
		vector.FillRect(dst, float32(k.Min.X-3), float32(k.Min.Y-2), float32(k.Dx()+6), float32(k.Dy()+3), color.NRGBA{16, 20, 28, 170}, false)
	}
	h.doc.Draw(dst)
	h.doc.DrawTop(dst)
}

// drawGains writes points where they were made, the more the bigger. where
// gives the place on the screen, if it is in view.
func (p *play) drawGains(dst *ebiten.Image, where func(x, y, z float64) (float64, float64, bool)) {
	for _, g := range p.gains {
		s, k := fmt.Sprintf("+%d", g.n), 2
		if g.n >= 50 {
			k = 3
		}
		sx, sy, ok := where(g.x, g.y, g.z)
		if !ok {
			continue
		}
		x := int(sx) - k*ui.TextWidth(s)/2
		y := int(sy - 12 - 36*(1-(1-g.age)*(1-g.age))) // fast at first
		a := uint8(255 * min(1, 3*(1-g.age)))
		for _, d := range [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
			ui.DrawTextScaled(dst, s, x+d[0], y+d[1], float64(k), color.NRGBA{40, 24, 0, a})
		}
		ui.DrawTextScaled(dst, s, x, y, float64(k), color.NRGBA{255, 208, 64, a})
	}
}

func (a *App) drawNotes(dst *ebiten.Image) {
	y := a.h/2 + 40
	for _, n := range a.notes {
		s := ui.Truncate(n.text, a.w-24)
		w := ui.TextWidth(s)
		x := (a.w - w) / 2
		vector.FillRect(dst, float32(x-6), float32(y-2), float32(w+12), 17, color.NRGBA{16, 20, 28, 210}, false)
		ui.DrawText(dst, s, x, y, color.NRGBA{255, 230, 160, 255})
		y += 18
	}
}
