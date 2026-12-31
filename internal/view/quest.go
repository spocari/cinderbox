package view

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/spocari/ui"

	"cinderbox/internal/game"
	"cinderbox/internal/script"
)

// What the screen shows of a world in destruction mode: what is next to be
// had, the way there, and a banner for whatever was achieved.

// banner is good news across the screen, one at a time.
type banner struct {
	title, text string
	spell       int // whose picture goes with it, or -1
	big         bool
	left        int // ticks it still shows
}

// goal is a line that says where to go.
type goal struct {
	text   string
	dx, dy float64 // the way there, on the screen
	ok     bool
}

// has reports whether the player can cast a spell.
func (p *play) has(i int) bool { return i >= 0 && i < len(p.known) && p.known[i] }

// step gives the spell n further among some, passing over those not known.
func (p *play) step(among []int, at, n int) int {
	for k := 1; k <= len(among); k++ {
		if i := among[((at+n*k)%len(among)+len(among))%len(among)]; p.has(i) {
			return i
		}
	}
	return p.pick
}

// learn finds out what is known now, and picks something that is.
func (p *play) learn() {
	p.known = game.Known(p.a.engine, p.scene)
	for i := range p.known {
		if p.has(p.pick) {
			break
		}
		if p.known[i] {
			p.pick = i
		}
	}
}

// locked says how a spell not known yet is come by.
func (p *play) locked(i int) string {
	s := p.a.engine.Quest.Steps[i]
	switch {
	case !s.In:
		return "only in free play"
	}
	var need []string
	if s.Points > p.scene.Points() {
		need = append(need, fmt.Sprintf("at %d points", s.Points))
	}
	if n := s.Tower - p.towers(); n == 1 {
		need = append(need, "from the next wizard's tower")
	} else if n > 1 {
		need = append(need, fmt.Sprintf("from the %s wizard's tower from now", ordinal(n)))
	}
	return strings.Join(need, ", ")
}

// towers is how many were destroyed.
func (p *play) towers() int { return p.scene.Quest().Towers(p.scene.Land()) }

func ordinal(n int) string {
	switch n {
	case 2:
		return "2nd"
	case 3:
		return "3rd"
	}
	return fmt.Sprintf("%dth", n)
}

// sealed is the spell that tower n gives, if the points don't reach for it yet.
func (p *play) sealed(n int) (name string, at int, ok bool) {
	for i, s := range p.a.engine.Quest.Steps {
		if s.In && n > 0 && s.Tower == n && s.Points > p.scene.Points() {
			return p.a.engine.Spells[i].Name, s.Points, true
		}
	}
	return "", 0, false
}

func (p *play) intro() {
	if p.scene.Quest().Mode == game.Destruction && p.scene.Points() == 0 {
		p.banners = append(p.banners, banner{"DESTROY THE TOWNS", "Points give spells. Wizard's towers hold the strongest", -1, false, 60 * 7})
	}
}

func spellOf(e *script.Engine, name string) int {
	return slices.IndexFunc(e.Spells, func(s script.Spell) bool { return s.Name == name })
}

// gloat is how the wizard laughs at a town destroyed, or at a wizard's tower.
func gloat(tower bool) string {
	if tower {
		return "laugh"
	}
	return "cackle"
}

// cheer takes in the news of a step.
func (p *play) cheer(e game.Event) {
	switch e.Kind {
	case game.Fell:
		t := p.scene.Land().TownAt(int(e.X), int(e.Y))
		tower := t != nil && t.Holds
		p.a.snd.speak(gloat(tower))
		if p.scene.Quest().Mode == game.Free {
			break // nothing to be earned, so no banner
		}
		b := banner{"DESTROYED", "The " + e.Name + " is no more", -1, false, 60 * 2}
		if tower {
			if name, at, ok := p.sealed(p.towers()); ok {
				b.text, b.spell, b.left = fmt.Sprintf("%s: sealed until %d points", name, at), spellOf(p.a.engine, name), 60*4
			}
		}
		p.banners = append(p.banners, b)
	case game.Soar:
		p.a.snd.play("learn", 1)
		p.banners = append(p.banners, banner{"YOU CAN FLY", "F to take off, Space up, Shift down", -1, false, 60 * 5})
	case game.Learn:
		p.learn()
		p.a.snd.play("learn", 1)
		p.banners = append(p.banners, banner{"NEW SPELL", e.Name, spellOf(p.a.engine, e.Name), false, 60 * 3})
	case game.Win:
		p.learn()
		p.a.snd.play("victory", 1)
		p.banners = append(p.banners, banner{"VICTORY", fmt.Sprintf("%s is yours, with %d points", e.Name, p.scene.Points()), spellOf(p.a.engine, e.Name), true, 60 * 12})
	}
}

// goals are the lines under the points.
func (p *play) goals() []goal {
	q := p.scene.Quest()
	if q.Mode != game.Destruction {
		return nil
	}
	var out []goal
	e, points := p.a.engine, p.scene.Points()
	// The next thing that takes only points.
	name, least, towers := "", 0, p.towers()
	if !game.CanFly(e, p.scene) {
		name, least = "Flying", e.Quest.Flying
	}
	for i, s := range e.Quest.Steps {
		if s.In && s.Points > points && s.Tower <= towers && (name == "" || s.Points < least) {
			name, least = e.Spells[i].Name, s.Points
		}
	}
	if name != "" {
		out = append(out, goal{text: fmt.Sprintf("Next: %s at %d", name, least)})
	}
	at := p.player()
	for _, tower := range []bool{true, false} {
		if tower && towers >= e.Quest.Steps[e.Quest.Last].Tower {
			continue
		}
		g, ok := game.Next(e, p.scene, tower, at.X, at.Y)
		if !ok {
			continue
		}
		dx, dy := float64(g.X)-at.X, float64(g.Y)-at.Y
		s := fmt.Sprintf("%s %.0f", title(g.Name), math.Hypot(dx, dy))
		if g.Part > 0 {
			s = fmt.Sprintf("%s %.0f%%, %.0f", title(g.Name), math.Floor(100*g.Part), math.Hypot(dx, dy))
		}
		if tower {
			if _, at, ok := p.sealed(towers + 1); ok {
				s += fmt.Sprintf(", needs %d", at)
			}
		}
		out = append(out, goal{s, dx, dy, true})
	}
	return out
}

func title(s string) string {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return s
	}
	return string(s[0]-32) + s[1:]
}

// arrow points from the middle of a box to where something is.
func (p *play) arrow(dst *ebiten.Image, r image.Rectangle, dx, dy float64) {
	x, y := dx*p.cam.cos-dy*p.cam.sin, (dx*p.cam.sin+dy*p.cam.cos)*p.cam.squash
	l := math.Hypot(x, y)
	if l < 1e-9 {
		return
	}
	x, y = x/l, y/l
	cx, cy := float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2
	c := color.NRGBA{255, 208, 64, 255}
	line := func(ax, ay, bx, by float64) { // ahead and to the side, in pixels
		vector.StrokeLine(dst, float32(cx+x*ax-y*ay), float32(cy+y*ax+x*ay), float32(cx+x*bx-y*by), float32(cy+y*bx+x*by), 1.5, c, true)
	}
	line(-5, 0, 5, 0)
	line(5, 0, 1, 4)
	line(5, 0, 1, -4)
}

func (p *play) drawBanner(dst *ebiten.Image) {
	if len(p.banners) == 0 {
		return
	}
	b := p.banners[0]
	k, y := 2, 84
	if b.big {
		k, y = 5, 88
	}
	a := min(1, float64(b.left)/20)
	w := max(k*ui.TextWidth(b.title), ui.TextWidth(b.text)+30)
	high := 13*k + 32
	vector.FillRect(dst, float32(p.a.w-w)/2-14, float32(y-6), float32(w+28), float32(high), color.NRGBA{16, 20, 28, uint8(215 * a)}, false)
	at := (p.a.w - k*ui.TextWidth(b.title)) / 2
	ui.DrawTextScaled(dst, b.title, at+k/2, y+k/2, float64(k), color.NRGBA{90, 40, 10, uint8(255 * a)})
	ui.DrawTextScaled(dst, b.title, at, y, float64(k), color.NRGBA{255, 208, 64, uint8(255 * a)})
	x := (p.a.w - ui.TextWidth(b.text)) / 2
	if b.spell >= 0 && b.spell < len(p.hud.icons) {
		x += 14
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Scale(2, 2)
		op.GeoM.Translate(float64(x-30), float64(y+13*k))
		op.ColorScale.ScaleAlpha(float32(a))
		dst.DrawImage(p.hud.icons[b.spell], op)
	}
	ui.DrawText(dst, b.text, x, y+13*k+6, color.NRGBA{235, 240, 246, uint8(255 * a)})
}

// modes are what a new world can be started in, by what the rules offer.
func modes(e *script.Engine) []string {
	if e.Quest == nil {
		return []string{game.Free}
	}
	return []string{game.Destruction, game.Free}
}
