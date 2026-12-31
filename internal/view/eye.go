package view

import (
	_ "embed"
	"image"
	"math"
	"math/bits"
	"slices"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"cinderbox/internal/sim"
)

// The view through the player's eyes. A sprite stack has no perspective, so
// this is drawn another way: the voxels around the player go to the graphics
// card, and a shader follows a ray for each pixel. eyedraw.go draws it, and what
// moves over it.
//
// There is room for 16 x 16 chunks. Each has its place by its coordinates
// modulo 16, so walking on replaces only what came into range. The outermost
// aren't used, or a ray would come back in on the other side.
const (
	eyeChunks = 16
	eyeReach  = eyeChunks/2 - 1 // chunks from the player's own
	eyeHigh   = 8               // above the feet
	eyeTile   = 4 * tile        // a chunk's width in the texture
	eyePitch  = 85 * math.Pi / 180
)

//go:embed eye.kage
var eyeSource []byte

var eyeShader = sync.OnceValues(func() (*ebiten.Shader, error) { return ebiten.NewShader(eyeSource) })

type eye struct {
	on     bool
	pitch  float64 // up from level
	z      float64 // of the eye; it follows steps in the ground smoothly
	mx, my float64
	held   bool // mx and my are from the frame before

	shader, things      *ebiten.Shader
	land                *ebiten.Image // the last picture, without what moves
	voxels, blocks, pal *ebiten.Image
	number              [sim.MaxMaterials][16]uint8 // in the palette, by tint
	near                []sim.At                    // places around the player's chunk, the nearest first
	slots               [eyeChunks * eyeChunks]eyeSlot
	buf                 [4 * 2 * tile * tile]byte
	glowing             [256]uint8            // numbers of what shines
	models              image.Image           // as models.sheet, to be read
	bits                map[image.Point][]bit // models by the place of their first slice
	cubes               []cube
	lamps               []lamp
	count               []int
	sorted              []int32
	v                   []ebiten.Vertex
	ix                  []uint16
}

// eyeSlot is what the textures have of a chunk.
type eyeSlot struct {
	c     *sim.Chunk
	stale uint64          // layers to send
	some  [4 * 8 * 4]byte // blocks with something in them, as in the texture
	hot   uint8           // sections where something shines
	glows []glow
}

// own is a texture that shares its place with nothing.
func own(w, h int) *ebiten.Image {
	return ebiten.NewImageWithOptions(image.Rect(0, 0, w, h), &ebiten.NewImageOptions{Unmanaged: true})
}

func newEye(r *sim.Rules) (*eye, error) {
	e := &eye{bits: map[image.Point][]bit{}}
	var err error
	if e.models, err = loadModelPicture(); err != nil {
		return nil, err
	}
	if e.things, err = thingsShader(); err != nil {
		return nil, err
	}
	if e.shader, err = eyeShader(); err != nil {
		return nil, err
	}
	e.voxels = own(eyeChunks*eyeTile, eyeChunks*eyeTile)
	e.blocks = own(eyeChunks*8, eyeChunks*4)
	e.pal = own(256, 2)
	pix := make([]byte, 4*256*2)
	n := 1
	each := 255 / len(r.Materials) // colours there is surely room for
	for i := range r.Materials {
		m := &r.Materials[i]
		if m.Kind == sim.Empty {
			continue
		}
		cols := m.Colors
		if len(cols) == 0 {
			cols = []uint32{0}
		}
		cols = cols[:min(len(cols), max(each, 1))]
		for t := range e.number[i] {
			e.number[i][t] = uint8(n + t%len(cols))
		}
		inside := m.Alpha
		if m.Kind != sim.Gas {
			inside = m.Alpha / 8
		}
		for _, c := range cols {
			if m.Glow >= 60 {
				e.glowing[n] = 1
			}
			copy(pix[4*n:], []byte{byte(c >> 16), byte(c >> 8), byte(c), m.Alpha})
			copy(pix[4*(256+n):], []byte{m.Glow, inside, 0, 255})
			n++
		}
	}
	e.pal.WritePixels(pix)
	for y := -eyeReach; y <= eyeReach; y++ {
		for x := -eyeReach; x <= eyeReach; x++ {
			e.near = append(e.near, sim.At{X: x, Y: y})
		}
	}
	slices.SortStableFunc(e.near, func(a, b sim.At) int { return a.X*a.X + a.Y*a.Y - b.X*b.X - b.Y*b.Y })
	return e, nil
}

// peek goes to the view through the player's eyes, or back.
func (p *play) peek(on bool) {
	if on == (p.eye != nil && p.eye.on) {
		return
	}
	if !on {
		p.eye.on = false
		p.first = true // a button still down isn't a spell
		ebiten.SetCursorMode(ebiten.CursorModeVisible)
		return
	}
	if p.eye == nil {
		e, err := newEye(p.scene.World().Rules)
		if err != nil {
			p.a.log("no first person view: " + err.Error())
			return
		}
		p.eye = e
	}
	e := p.eye
	for i := range e.slots {
		e.slots[i].stale = ^uint64(0) // the other view took the news meanwhile
	}
	e.on, e.held, e.pitch, e.z = true, false, 0, p.to[2]+eyeHigh
	p.click, p.first = false, true
	ebiten.SetCursorMode(ebiten.CursorModeCaptured)
	p.a.say("Look with the mouse, cast at the cross. G or Esc goes back")
}

// steer turns the head. It reports whether the mouse can be cast with.
func (p *play) steer() bool {
	e := p.eye
	k := ebiten.IsKeyPressed
	if k(ebiten.KeyQ) {
		p.turn += 0.03
	}
	if k(ebiten.KeyE) {
		p.turn -= 0.03
	}
	if k(ebiten.KeyR) {
		e.pitch += 0.02
	}
	if k(ebiten.KeyV) {
		e.pitch -= 0.02
	}
	x, y := ebiten.CursorPositionF()
	mine := ebiten.CursorMode() == ebiten.CursorModeCaptured
	if !mine {
		// A browser lets go of the cursor on Esc, and gives it only on a click.
		e.held = false
		if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
			ebiten.SetCursorMode(ebiten.CursorModeCaptured)
			p.first = true // that click isn't a spell
		}
	} else {
		if e.held {
			p.turn -= (x - e.mx) * 0.005
			e.pitch -= (y - e.my) * 0.005
		}
		e.held = true
	}
	e.mx, e.my = x, y
	e.pitch = min(max(e.pitch, -eyePitch), eyePitch)
	p.cam.angle = p.turn
	return mine
}

// send brings the textures up to the world, the nearest chunks first, for as
// long as limit says.
func (e *eye) send(w *sim.World, land *terrain, x, y float64, limit time.Duration) {
	start := time.Now()
	mid := sim.ChunkOf(int(math.Floor(x)), int(math.Floor(y)))
	late := false
	for _, d := range e.near {
		at := sim.At{X: mid.X + d.X, Y: mid.Y + d.Y}
		s := &e.slots[at.Y&(eyeChunks-1)*eyeChunks+at.X&(eyeChunks-1)]
		c := w.Chunk(at)
		if s.c != c {
			s.c, s.stale, s.hot, s.glows = c, ^uint64(0), 0, s.glows[:0]
			if s.some != [len(s.some)]byte{} { // another chunk's
				clear(s.some[:])
				e.sendBlocks(at, s)
			}
		}
		if c == nil {
			continue
		}
		if n := c.TakeDrawn(); n != 0 {
			s.stale |= n
			if q := land.patches[at]; q != nil { // it won't hear of it otherwise
				q.stale |= n | n>>1
				q.reckon = true
			}
		}
		if s.stale != 0 && !late {
			e.sendChunk(at, s, land)
			late = time.Since(start) > limit
		}
	}
}

// place is where a chunk's part of a texture begins.
func (e *eye) place(at sim.At, w, h int) image.Point {
	return image.Pt(at.X&(eyeChunks-1)*w, at.Y&(eyeChunks-1)*h)
}

func (e *eye) sendChunk(at sim.At, s *eyeSlot, land *terrain) {
	const wide = 2 * tile // a section of 8 layers is two tiles
	for l := range secCount {
		if s.stale>>(l*secLayers)&0xff == 0 {
			continue
		}
		var some [16]byte
		hot := uint8(0)
		for z := range secLayers {
			for y := range tile {
				out := e.buf[4*(y*wide+z/4*tile)+z%4:]
				for x, v := range s.c.Row(y, l*secLayers+z) {
					n := e.number[v.Mat()%sim.MaxMaterials][v.Tint()&15]
					out[4*x] = n
					some[y/8*4+x/8] |= n
					hot |= e.glowing[n]
				}
			}
		}
		s.hot = s.hot&^(1<<l) | hot<<l
		for i, n := range some {
			if n != 0 {
				n = 255
			}
			s.some[4*(i/4*8+i%4+l/4*4)+l%4] = n
		}
		o := e.place(at, eyeTile, eyeTile).Add(image.Pt(l%2*wide, l/2*tile))
		e.voxels.SubImage(image.Rectangle{Min: o, Max: o.Add(image.Pt(wide, tile))}).(*ebiten.Image).WritePixels(e.buf[:])
	}
	s.stale = 0
	s.glows = s.glows[:0]
	if s.hot != 0 {
		low, high := bits.TrailingZeros8(s.hot)*secLayers, bits.Len8(s.hot)*secLayers-1
		s.glows = land.shining(s.c, low, high, s.glows)
	}
	e.sendBlocks(at, s)
}

func (e *eye) sendBlocks(at sim.At, s *eyeSlot) {
	o := e.place(at, 8, 4)
	e.blocks.SubImage(image.Rectangle{Min: o, Max: o.Add(image.Pt(8, 4))}).(*ebiten.Image).WritePixels(s.some[:])
}
