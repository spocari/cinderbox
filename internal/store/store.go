// Package store keeps what was changed in a world: for each region, the
// deltas of its chunks, and nothing of what the generator makes.
//
// A region is a square of chunks (sim.RegionSize) and one file. Its bytes,
// compressed: the names of the materials it mentions, then for each changed
// chunk its number in the region and its delta. Names, because a material's
// number changes when the rules do.
package store

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"

	"cinderbox/internal/sim"
)

// Files is where a world is kept. Read gives nil, nil for what isn't there.
type Files interface {
	Read(name string) ([]byte, error)
	Write(name string, b []byte) error
}

// Memory keeps files as long as the program runs.
type Memory map[string][]byte

func (m Memory) Read(name string) ([]byte, error)  { return m[name], nil }
func (m Memory) Write(name string, b []byte) error { m[name] = b; return nil }

type region struct {
	deltas map[int]sim.Delta
	dirty  bool
}

// Store is the deltas of a world, read when first needed.
type Store struct {
	files   Files
	rules   *sim.Rules
	regions map[sim.At]*region
}

// New is the store of the world kept in files.
func New(files Files, rules *sim.Rules) *Store {
	return &Store{files: files, rules: rules, regions: map[sim.At]*region{}}
}

func fileName(r sim.At) string { return fmt.Sprintf("r.%d.%d.cbx", r.X, r.Y) }

func (s *Store) region(at sim.At) (*region, error) {
	if r := s.regions[at]; r != nil {
		return r, nil
	}
	r := &region{deltas: map[int]sim.Delta{}}
	b, err := s.files.Read(fileName(at))
	if err == nil && b != nil {
		r.deltas, err = decode(b, s.rules)
	}
	if err != nil {
		// Never write over a file that couldn't be read.
		return nil, fmt.Errorf("%s: %w", fileName(at), err)
	}
	s.regions[at] = r
	return r, nil
}

// Get is a chunk's delta, nil if it has none.
func (s *Store) Get(at sim.At) (sim.Delta, error) {
	ra, i := at.Region()
	r, err := s.region(ra)
	if err != nil {
		return nil, err
	}
	return r.deltas[i], nil
}

// Put sets a chunk's delta. It is written at the next Flush.
func (s *Store) Put(at sim.At, d sim.Delta) error {
	ra, i := at.Region()
	r, err := s.region(ra)
	if err != nil {
		return err
	}
	if slices.Equal(r.deltas[i], d) {
		return nil
	}
	r.dirty = true
	if len(d) == 0 {
		delete(r.deltas, i)
	} else {
		r.deltas[i] = d
	}
	return nil
}

// Flush writes the regions that changed. used says which are still needed;
// the others are let go.
func (s *Store) Flush(used func(region sim.At) bool) error {
	var errs []error
	for at, r := range s.regions {
		if r.dirty {
			if err := s.files.Write(fileName(at), encode(r.deltas, s.rules)); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", fileName(at), err))
				continue
			}
			r.dirty = false
		}
		if used != nil && !used(at) {
			delete(s.regions, at)
		}
	}
	return errors.Join(errs...)
}

const magic = "CBX1"

func encode(deltas map[int]sim.Delta, rules *sim.Rules) []byte {
	var used [sim.MaxMaterials]bool
	nums := make([]int, 0, len(deltas))
	for i, d := range deltas {
		nums = append(nums, i)
		for _, e := range d {
			used[e.M] = true
		}
	}
	slices.Sort(nums)
	var raw []byte
	var names []sim.Mat
	for m, u := range used {
		if u {
			names = append(names, sim.Mat(m))
		}
	}
	raw = binary.AppendUvarint(raw, uint64(len(names)))
	for _, m := range names {
		n := rules.Materials[m].Name
		raw = append(raw, byte(m))
		raw = binary.AppendUvarint(raw, uint64(len(n)))
		raw = append(raw, n...)
	}
	raw = binary.AppendUvarint(raw, uint64(len(nums)))
	for _, i := range nums {
		raw = append(raw, byte(i))
		raw = sim.AppendDelta(raw, deltas[i])
	}
	var out bytes.Buffer
	out.WriteString(magic)
	z, _ := flate.NewWriter(&out, flate.DefaultCompression)
	_, _ = z.Write(raw)
	_ = z.Close()
	return out.Bytes()
}

var errBroken = errors.New("not a region file, or a broken one")

func decode(b []byte, rules *sim.Rules) (map[int]sim.Delta, error) {
	if len(b) < len(magic) || string(b[:len(magic)]) != magic {
		return nil, errBroken
	}
	raw, err := io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(b[len(magic):])), 1<<28))
	if err != nil {
		return nil, errBroken
	}
	num := func() int {
		v, n := binary.Uvarint(raw)
		if n <= 0 || v > uint64(len(raw)) {
			return -1
		}
		raw = raw[n:]
		return int(v)
	}
	var to [256]int // -1: unknown now
	for i := range to {
		to[i] = -1
	}
	for range num() {
		if len(raw) == 0 {
			return nil, errBroken
		}
		m := raw[0]
		raw = raw[1:]
		n := num()
		if n < 0 || n > len(raw) {
			return nil, errBroken
		}
		if x, ok := rules.Lookup(string(raw[:n])); ok {
			to[m] = int(x)
		}
		raw = raw[n:]
	}
	out := map[int]sim.Delta{}
	n := num()
	if n < 0 || n > sim.RegionSize*sim.RegionSize {
		return nil, errBroken
	}
	for range n {
		if len(raw) == 0 {
			return nil, errBroken
		}
		i := int(raw[0])
		var d sim.Delta
		if d, raw, err = sim.ReadDelta(raw[1:]); err != nil {
			return nil, err
		}
		keep := d[:0]
		for _, e := range d {
			if to[e.M] >= 0 { // a material that is gone: the land as it was
				e.M = sim.Mat(to[e.M])
				keep = append(keep, e)
			}
		}
		out[i] = keep
	}
	return out, nil
}
