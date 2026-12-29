package sim

import (
	"encoding/binary"
	"errors"
	"math/bits"
)

// Edit is one voxel that isn't as it was: its number in the chunk (Index)
// and what it is made of now.
type Edit struct {
	I uint16
	M Mat
}

// Delta is what differs in a chunk, by number. It is all that is kept of a
// chunk, and all that has to be sent of one: whoever has the seed makes the
// rest.
type Delta []Edit

// Delta compares a chunk with what the generator made of it. What was
// changed and changed back isn't in it.
func (c *Chunk) Delta() Delta {
	if !c.edited {
		return nil
	}
	var d Delta
	for i, m := range c.base {
		if v := c.cells[i].Mat(); v != m {
			d = append(d, Edit{uint16(i), v})
		}
	}
	return d
}

// TakeNews reports whether anything was written since it was last asked.
func (c *Chunk) TakeNews() bool {
	n := c.news
	c.news = false
	return n
}

// Lost gives f each voxel of watch, one bit each by number, that was written
// since the last Changes and isn't what the generator made any more: where
// and of what it was. It takes them out of watch, so each is given once.
func (c *Chunk) Lost(watch []uint64, f func(x, y, z int, was Mat)) {
	for k, b := range c.touched {
		for b &= watch[k]; b != 0; b &= b - 1 {
			i := k<<6 | bits.TrailingZeros64(b)
			if c.cells[i].Mat() != c.base[i] {
				watch[k] &^= 1 << (i & 63)
				f(c.X<<ChunkBits+i&chunkMask, c.Y<<ChunkBits+i>>ChunkBits&chunkMask, i>>(2*ChunkBits), c.base[i])
			}
		}
	}
}

// Changes gives the voxels written since it was last asked, as they are now.
func (c *Chunk) Changes(into Delta) Delta {
	if !c.writes {
		return into
	}
	c.writes = false
	for k, b := range c.touched {
		if b == 0 {
			continue
		}
		c.touched[k] = 0
		for ; b != 0; b &= b - 1 {
			i := k<<6 | bits.TrailingZeros64(b)
			into = append(into, Edit{uint16(i), c.cells[i].Mat()})
		}
	}
	return into
}

// Apply writes edits from elsewhere into a loaded chunk, in a world that is
// not stepped but follows another.
func (w *World) Apply(at At, d Delta) {
	c := w.chunks[at]
	if c == nil {
		return
	}
	bx, by := at.X<<ChunkBits, at.Y<<ChunkBits
	for _, e := range d {
		i := int(e.I)
		x, y, z := i&chunkMask, i>>ChunkBits&chunkMask, i>>(2*ChunkBits)
		if z == 0 || int(e.M) >= len(w.Rules.Materials) || c.cells[i].Mat() == e.M {
			continue
		}
		c.cells[i] = 0
		if e.M != Air {
			c.cells[i] = Cell(e.M) | tintAt(bx+x, by+y, z)
		}
		c.redraw(x, y, z)
		c.edited = true
	}
}

// ErrDelta is a delta that can't be read.
var ErrDelta = errors.New("sim: broken delta")

// AppendDelta writes a delta as bytes: how many runs, then for each the gap
// since the last one, its length and its material.
func AppendDelta(b []byte, d Delta) []byte {
	runs := 0
	each := func(f func(gap, n int, m Mat)) {
		end := 0
		for i := 0; i < len(d); {
			j := i + 1
			for j < len(d) && d[j].M == d[i].M && int(d[j].I) == int(d[i].I)+j-i {
				j++
			}
			f(int(d[i].I)-end, j-i, d[i].M)
			end = int(d[i].I) + j - i
			i = j
		}
	}
	each(func(int, int, Mat) { runs++ })
	b = binary.AppendUvarint(b, uint64(runs))
	each(func(gap, n int, m Mat) {
		b = binary.AppendUvarint(b, uint64(gap))
		b = binary.AppendUvarint(b, uint64(n))
		b = append(b, byte(m))
	})
	return b
}

// ReadDelta reads what AppendDelta wrote and gives the bytes after it.
func ReadDelta(b []byte) (Delta, []byte, error) {
	num := func() (int, bool) {
		v, n := binary.Uvarint(b)
		if n <= 0 || v > ChunkVoxels {
			return 0, false
		}
		b = b[n:]
		return int(v), true
	}
	runs, ok := num()
	if !ok {
		return nil, nil, ErrDelta
	}
	var d Delta
	at := 0
	for range runs {
		gap, ok := num()
		n, ok2 := num()
		if !ok || !ok2 || n == 0 || len(b) == 0 || at+gap+n > ChunkVoxels {
			return nil, nil, ErrDelta
		}
		m := Mat(b[0])
		b = b[1:]
		at += gap
		for range n {
			d = append(d, Edit{uint16(at), m})
			at++
		}
	}
	return d, b, nil
}

// Edited reports whether anything was written into a chunk since it was
// loaded, or it came with a delta.
func (c *Chunk) Edited() bool { return c.edited }
