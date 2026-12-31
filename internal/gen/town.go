package gen

import (
	"sync"

	"cinderbox/internal/sim"
)

// Towns: places people built, from an outpost to a city. The world is cut
// into large squares, each with one town at most and all of it within, slopes
// around it included: so whoever asks about a column has one town to look at,
// and towns never meet.
//
// A town levels its ground. Streets are drawn on a plan of it, then houses are
// put along them, front to the street, where the plan is still free.

// Towns are the towns of a world.
type Towns struct {
	Every  int     // the squares' side
	Chance float64 // that one has a town, if the land allows
	Skirt  int     // voxels in which a town's level ground goes over into the land
	Kinds  []Town
}

// Town is one kind of town. Lengths are in voxels, from the middle.
type Town struct {
	Name   string
	Holds  bool    // what stands in its middle is what counts of it: see Site.Counts
	Share  float64 // how frequent it is beside the other kinds
	In     In      // the regions it is in
	Radius int
	Ways   int // roads through the middle and out: 1 or 2
	Gap    int // most free space between two houses
	Street Street
	Lanes  Street // the smaller ones beside; Apart 0: none
	Square int    // half its side; 0: none
	Paved  sim.Mat
	Middle *Piece // what stands on it
	Stalls Yard   // and around that; Count 0: none
	Wall   Wall   // High 0: none
	Houses []House
	Along  []Row
	Yards  []Yard
}

// Street is how a street looks.
type Street struct {
	Mat    sim.Mat
	Wide   int
	Wander int // how far it strays from a straight line
	Apart  int // from one to the next
}

// Wall is what surrounds a town: a square with its corners cut off.
type Wall struct {
	Mat               sim.Mat
	High, Thick, Gate int
	Tower             *Piece // at corners and gates
}

// Piece is a thing a town uses, in its variants.
type Piece struct {
	Stamps []Stamp
	Sink   int
	Soft   bool
}

// House is a piece that stands along streets. Its front is its low y side.
type House struct {
	Piece
	Share       float64
	Least, Most int     // of it in a town; the least come first and stand most central. Most 0: any number
	From, To    float64 // where, 0 the middle and 1 the edge
}

// Row is a piece that stands beside streets, every so many voxels.
type Row struct {
	Piece
	Every int
}

// Yard is a piece strewn over what is left free.
type Yard struct {
	Piece
	Count    int
	From, To float64
}

// Site is a town in its place.
type Site struct {
	*Town
	X, Y  int // the middle
	High  int // its ground
	reach int // to where it changes the land
	seed  uint32
	once  sync.Once // for the plan, drawn when first needed
	wide  int       // of plan
	plan  []uint8   // see below
	put   []place
}

const (
	free uint8 = iota
	street
	lane
	square
	taken
)

type place struct {
	s       *Stamp
	turn    int
	x, y, z int
	soft    bool
}

const (
	moat   = 2  // level ground outside a town's edge
	inTown = 10 // off is in tenths
)

// off is how far a place is from a town's middle, in tenths of a voxel,
// measured so that all places equally far make a square without corners.
func off(dx, dy int) int {
	dx, dy = max(dx, -dx), max(dy, -dy)
	return max(10*dx, 10*dy, 7*(dx+dy))
}

// TownAt is the town whose land a column belongs to, or nil.
func (g *World) TownAt(x, y int) *Site {
	t := &g.Spec.Towns
	if len(t.Kinds) == 0 {
		return nil
	}
	s := g.place(floor(x, t.Every), floor(y, t.Every))
	if s == nil || off(x-s.X, y-s.Y) >= s.reach*inTown {
		return nil
	}
	return s
}

// place is the town in a square, or nil. It is looked for once.
func (g *World) place(gx, gy int) *Site {
	key := [2]int{gx, gy}
	if s, ok := g.sites.Load(key); ok {
		return s.(*Site)
	}
	s, _ := g.sites.LoadOrStore(key, g.found(gx, gy))
	return s.(*Site)
}

// site is place with the town's plan drawn.
func (g *World) site(gx, gy int) *Site {
	s := g.place(gx, gy)
	if s != nil {
		s.once.Do(s.draw)
	}
	return s
}

// Nearest is the town nearest to a place among those that ok wants, or nil if
// there is none some squares around.
func (g *World) Nearest(x, y int, ok func(*Site) bool) *Site {
	const far = 5
	t := &g.Spec.Towns
	if len(t.Kinds) == 0 {
		return nil
	}
	var best *Site
	least := 0
	gx, gy := floor(x, t.Every), floor(y, t.Every)
	for r := 0; r <= far; r++ {
		// Whatever is in this ring or further is at least so far away.
		if d := (r - 1) * t.Every; best != nil && d > 0 && d*d > least {
			break
		}
		for j := -r; j <= r; j++ {
			for i := -r; i <= r; i++ {
				if max(i, -i, j, -j) != r {
					continue
				}
				s := g.place(gx+i, gy+j)
				if s == nil {
					continue
				}
				d := (s.X-x)*(s.X-x) + (s.Y-y)*(s.Y-y)
				if (best == nil || d < least) && ok(s) {
					best, least = s, d
				}
			}
		}
	}
	return best
}

// Counts reports whether a voxel of something built counts for how much of a
// town is left: what stands above its ground, within its wall. Of a town that
// holds something it is only what stands in the middle.
func (s *Site) Counts(x, y, z int) bool {
	if z <= s.High {
		return false
	}
	if m := s.Middle; s.Holds && m != nil {
		w, d := m.Stamps[0].W, m.Stamps[0].D
		x, y = x-s.X+w/2, y-s.Y+d/2
		return x >= 0 && y >= 0 && x < w && y < d
	}
	return off(x-s.X, y-s.Y) <= s.inner()*inTown
}

// Size is how many voxels count, about: things in each other's way are few.
func (s *Site) Size() int {
	s.once.Do(s.draw)
	n := 0
	for i := range s.put {
		p := &s.put[i]
		if p.soft || s.Holds && i > 0 || s.Wall.Tower != nil && s.Wall.Tower.has(p.s) {
			continue
		}
		for k, m := range p.s.Cells {
			if m > 0 && p.z+k/(p.s.W*p.s.D) > s.High {
				n++
			}
		}
	}
	return n
}

func (p *Piece) has(s *Stamp) bool {
	for i := range p.Stamps {
		if s == &p.Stamps[i] {
			return true
		}
	}
	return false
}

// inner is how far from the middle things may stand.
func (s *Site) inner() int {
	n := s.Radius - 2
	if s.Wall.High > 0 {
		n -= s.Wall.Thick
	}
	return n
}

// found looks for a place for a town in a square.
func (g *World) found(gx, gy int) *Site {
	t := &g.Spec.Towns
	seed := g.Seed ^ 0x70b45e1d
	h := func(i int32) uint32 { return Hash(seed, int32(gx), int32(gy), i) }
	if float64(h(0)>>8)/(1<<24) >= t.Chance {
		return nil
	}
	// The kinds that are to be had where most of the square is.
	region := g.RegionAt(gx*t.Every+t.Every/2, gy*t.Every+t.Every/2)
	sum := 0.0
	var kind *Town
	for i := range t.Kinds {
		if t.Kinds[i].In.Has(region) {
			sum += t.Kinds[i].Share
			kind = &t.Kinds[i]
		}
	}
	if kind == nil {
		return nil
	}
	for i, at := 0, float64(float64(h(1)>>8)/(1<<24)*sum); i < len(t.Kinds); i++ {
		if !t.Kinds[i].In.Has(region) {
			continue
		}
		if at -= t.Kinds[i].Share; at < 0 {
			kind = &t.Kinds[i]
			break
		}
	}
	s := &Site{Town: kind, reach: kind.Radius + moat + t.Skirt, seed: h(2)}
	room := t.Every - 2*s.reach
	low, top := g.Spec.Sea+g.Spec.Beach+2, sim.Height-2-kind.tallest()
	if low > top {
		return nil // no room for its towers
	}
	for try := range int32(8) {
		s.X = gx*t.Every + s.reach + int(h(3+2*try)%uint32(room))
		s.Y = gy*t.Every + s.reach + int(h(4+2*try)%uint32(room))
		if off(s.X, s.Y) <= s.reach*inTown {
			continue // players begin there
		}
		if !kind.In.Has(g.RegionAt(s.X, s.Y)) {
			continue
		}
		wet, high, n := 0, 0, 0
		lowest, highest := sim.Height, 0
		for dy := -2; dy <= 2; dy++ {
			for dx := -2; dx <= 2; dx++ {
				k := int(g.raw(s.X+dx*kind.Radius/2, s.Y+dy*kind.Radius/2))
				if k <= g.Spec.Sea {
					wet++
				}
				lowest, highest = min(lowest, k), max(highest, k)
				high, n = high+k, n+1
			}
		}
		s.High = min(max(high/n, low), top)
		// Not in a lake, not on a cliff.
		if wet > n/5 || highest-s.High > t.Skirt*2/3 || s.High-lowest > t.Skirt*2/3 {
			continue
		}
		return s
	}
	return nil
}

func (t *Town) tallest() int {
	n := t.Wall.High + 2
	look := func(p *Piece) {
		for i := range p.Stamps {
			n = max(n, p.Stamps[i].H-p.Sink)
		}
	}
	if t.Middle != nil {
		look(t.Middle)
	}
	if t.Wall.Tower != nil {
		look(t.Wall.Tower)
	}
	for i := range t.Houses {
		look(&t.Houses[i].Piece)
	}
	look(&t.Stalls.Piece)
	for i := range t.Yards {
		look(&t.Yards[i].Piece)
	}
	return n
}

// ---- The plan ----

// line is a street on the plan: along x if flat, else along y.
type line struct {
	flat   bool
	c      int // the other coordinate
	half   int // of its width
	wander int
	far    int // how far along it goes, both ways
	side   int // the only side houses stand on, or 0
	n      uint32
}

func (s *Site) at(x, y int) *uint8 { return &s.plan[x+s.reach+s.wide*(y+s.reach)] }

// bend is how far a street strays at a place along it: nothing in the middle
// and at the edge, where it has to meet square and gate.
func (s *Site) bend(l *line, t int) int {
	r := s.Radius
	a := max(t, -t)
	if l.wander == 0 || a >= r {
		return 0
	}
	n := Noise(s.seed+l.n, float64(t)/30, 0.5, 0)
	return int(float64(float64(n*float64(l.wander)) * float64(4*a*(r-a)) / float64(r*r)))
}

func (s *Site) draw() {
	s.wide = 2*s.reach + 1
	s.plan = make([]uint8, s.wide*s.wide)
	dice := s.seed
	roll := func(n int) int { // from 0 up to n, n left out
		dice++
		return int(Hash(s.seed, int32(dice), 77, 0) % uint32(max(1, n)))
	}
	inner := s.inner()

	var lines []line
	for i := range min(s.Ways, 2) {
		lines = append(lines, line{flat: i == 0, half: s.Street.Wide / 2, wander: s.Street.Wander, far: s.reach - 1, n: uint32(i)})
	}
	if q := s.Square; q > 0 {
		for i := range 4 {
			lines = append(lines, line{flat: i&1 == 0, c: (i&2 - 1) * q, far: q, side: i&2 - 1})
		}
	}
	if a := s.Lanes.Apart; a > 0 {
		for c := a; c < inner-8; c += a {
			for i := range 4 {
				lines = append(lines, line{flat: i&1 == 0, c: (i&2 - 1) * c, half: s.Lanes.Wide / 2, wander: s.Lanes.Wander, far: inner, n: uint32(c*4 + i)})
			}
		}
	}
	for i := len(lines) - 1; i >= 0; i-- { // the main ones over the others
		l := &lines[i]
		if l.side != 0 {
			continue
		}
		what := street
		if l.c != 0 {
			what = lane
		}
		for t := -l.far; t <= l.far; t++ {
			for k := -l.half; k <= l.half; k++ {
				x, y := t, l.c+s.bend(l, t)+k
				if !l.flat {
					x, y = y, x
				}
				if what == street || off(x, y) <= inner*inTown {
					*s.at(x, y) = what
				}
			}
		}
	}
	for y := -s.Square; y <= s.Square && s.Square > 0; y++ {
		for x := -s.Square; x <= s.Square; x++ {
			*s.at(x, y) = square
		}
	}

	pick := func(p *Piece) *Stamp { return &p.Stamps[roll(len(p.Stamps))] }
	set := func(p *Piece, st *Stamp, turn, x, y int) { // its middle at x, y
		w, d := st.W, st.D
		if turn&1 != 0 {
			w, d = d, w
		}
		for j := y - d/2; j < y-d/2+d; j++ {
			for i := x - w/2; i < x-w/2+w; i++ {
				*s.at(i, j) = taken
			}
		}
		s.put = append(s.put, place{st, turn, s.X + x, s.Y + y, s.High + 1 - p.Sink, p.Soft})
	}
	// fits reports whether a piece's ground is free, and what is around it
	// not taken. on is what it stands on: free ground, or the square.
	fits := func(st *Stamp, turn, x, y, around int, on uint8) bool {
		w, d := st.W, st.D
		if turn&1 != 0 {
			w, d = d, w
		}
		x0, y0 := x-w/2, y-d/2
		x1, y1 := x0+w-1, y0+d-1
		if max(off(x0, y0), off(x1, y0), off(x0, y1), off(x1, y1)) > inner*inTown {
			return false
		}
		for j := y0 - around; j <= y1+around; j++ {
			for i := x0 - around; i <= x1+around; i++ {
				k := *s.at(i, j)
				if k == taken || k != on && i >= x0 && i <= x1 && j >= y0 && j <= y1 {
					return false
				}
			}
		}
		return true
	}

	if s.Middle != nil {
		set(s.Middle, pick(s.Middle), 0, 0, 0)
	}
	if t := s.Wall.Tower; t != nil && s.Wall.High > 0 {
		r := s.Radius - s.Wall.Thick/2
		k := r * 3 / 7
		at := [][2]int{{r, k}, {r, -k}, {-r, k}, {-r, -k}, {k, r}, {-k, r}, {k, -r}, {-k, -r}}
		g := s.Wall.Gate/2 + 1 + t.Stamps[0].W/2
		if s.Ways > 0 {
			at = append(at, [][2]int{{r, g}, {r, -g}, {-r, g}, {-r, -g}}...)
		}
		if s.Ways > 1 {
			at = append(at, [][2]int{{g, r}, {-g, r}, {g, -r}, {-g, -r}}...)
		}
		for i, p := range at {
			near := false // to one that stands already
			for _, q := range at[:i] {
				near = near || max(p[0]-q[0], q[0]-p[0], p[1]-q[1], q[1]-p[1]) < t.Stamps[0].W
			}
			if !near {
				set(t, pick(t), 0, p[0], p[1])
			}
		}
	}

	// settle puts a house on its lot and paves the way to its door, so that
	// nothing is put there.
	settle := func(p *Piece, st *Stamp, turn, x, y int) {
		set(p, st, turn, x, y)
		for k := -3; k <= 3; k++ {
			for r := 1; r <= 4; r++ {
				i, j := x+k, y-st.D/2-r
				switch turn {
				case 1:
					i, j = x-st.D/2+st.D-1+r, y+k
				case 2:
					i, j = x+k, y-st.D/2+st.D-1+r
				case 3:
					i, j = x-st.D/2-r, y+k
				}
				if q := s.at(i, j); *q == free {
					*q = street
				} else {
					break
				}
			}
		}
	}
	// lot is where a house stands whose side along the street starts at t.
	lot := func(l *line, side, t int, st *Stamp) (turn, x, y int) {
		mid := t + st.W/2
		edge := l.c + s.bend(l, mid) + side*(l.half+2)
		if side < 0 {
			edge -= st.D - 1
			turn = 2
		}
		x, y = mid, edge+st.D/2
		if !l.flat {
			x, y = y, x
			turn = 3 - turn
			if side < 0 {
				turn = 1
			}
		}
		return turn, x, y
	}
	count := make([]int, len(s.Houses))
	may := func(k int, x, y int) bool {
		h, at := &s.Houses[k], off(x, y)
		return (h.Most == 0 || count[k] < max(h.Most, h.Least)) &&
			at >= int(float64(h.From*float64(s.Radius*inTown))) && at <= int(float64(h.To*float64(s.Radius*inTown)))
	}
	for k := range s.Houses {
		h := &s.Houses[k]
	next:
		for range h.Least {
			st := pick(&h.Piece)
			for r := range s.Radius { // the most central place
				for i := range lines {
					l := &lines[i]
					if r > l.far {
						continue
					}
					for way := range 4 {
						side, t := way&1*2-1, (way&2-1)*r-st.W/2
						if l.side != 0 && l.side != side {
							continue
						}
						if turn, x, y := lot(l, side, t, st); may(k, x, y) && fits(st, turn, x, y, 1, free) {
							settle(&h.Piece, st, turn, x, y)
							count[k]++
							continue next
						}
					}
				}
			}
		}
	}
	choose := func(x, y int) int {
		sum := 0.0
		for k := range s.Houses {
			if may(k, x, y) {
				sum += s.Houses[k].Share
			}
		}
		at := float64(float64(roll(1<<20)) / (1 << 20) * sum)
		for k := range s.Houses {
			if !may(k, x, y) {
				continue
			}
			if at -= s.Houses[k].Share; at < 0 {
				return k
			}
		}
		return -1
	}
	for i := range lines {
		l := &lines[i]
		for _, side := range [2]int{-1, 1} {
			if l.side != 0 && l.side != side {
				continue
			}
			for t := -min(l.far, inner); t <= min(l.far, inner); {
				x, y := t, l.c
				if !l.flat {
					x, y = y, x
				}
				done := false
				for try := 0; try < 3 && !done; try++ {
					k := choose(x, y)
					if k < 0 {
						break
					}
					p := &s.Houses[k].Piece
					st := pick(p)
					if turn, x, y := lot(l, side, t, st); fits(st, turn, x, y, 1, free) {
						settle(p, st, turn, x, y)
						count[k]++
						t += st.W + 1 + roll(s.Gap+1)
						done = true
					}
				}
				if !done {
					t += 2
				}
			}
		}
	}
	for range s.Stalls.Count {
		st, turn := pick(&s.Stalls.Piece), roll(4)
		for range 60 {
			x, y := roll(2*s.Square+1)-s.Square, roll(2*s.Square+1)-s.Square
			// The streets go on over the square.
			if min(max(x, -x), max(y, -y)) > s.Street.Wide/2+st.W/2 && fits(st, turn, x, y, 1, square) {
				set(&s.Stalls.Piece, st, turn, x, y)
				break
			}
		}
	}
	for k := range s.Along {
		a := &s.Along[k]
		for i := range lines {
			l := &lines[i]
			side := l.side
			for t := -min(l.far, inner) + a.Every/2; t <= min(l.far, inner); t += a.Every {
				if l.side == 0 {
					side = (roll(2))*2 - 1
				}
				st := pick(&a.Piece)
				x, y := t, l.c+s.bend(l, t)+side*(l.half+1+st.D/2)
				if !l.flat {
					x, y = y, x
				}
				if fits(st, 0, x, y, 0, free) {
					set(&a.Piece, st, 0, x, y)
				}
			}
		}
	}
	for k := range s.Yards {
		a := &s.Yards[k]
		for range a.Count {
			st, turn := pick(&a.Piece), roll(4)
			for range 60 {
				x, y := roll(2*inner+1)-inner, roll(2*inner+1)-inner
				if d := float64(off(x, y)); d < float64(a.From*float64(s.Radius*inTown)) || d > float64(a.To*float64(s.Radius*inTown)) {
					continue
				}
				if fits(st, turn, x, y, 1, free) {
					set(&a.Piece, st, turn, x, y)
					break
				}
			}
		}
	}
}

// clear reports whether something wild so wide may stand at a place.
func (s *Site) clear(x, y, wide int) bool {
	s.once.Do(s.draw)
	x, y = x-s.X, y-s.Y
	if off(x, y) <= (s.Radius+moat+wide/2)*inTown {
		return false
	}
	for j := max(y-3, -s.reach); j <= min(y+3, s.reach); j++ {
		for i := max(x-3, -s.reach); i <= min(x+3, s.reach); i++ {
			if *s.at(i, j) != free {
				return false
			}
		}
	}
	return true
}

// ---- Building ----

// build puts what a chunk has of towns into it; hard leaves out what is soft.
func (g *World) build(bx, by int, tops *[sim.ChunkSize * sim.ChunkSize]int, hard bool, out *[sim.ChunkVoxels]sim.Mat) {
	t := &g.Spec.Towns
	if len(t.Kinds) == 0 {
		return
	}
	const n = sim.ChunkSize
	for gy := floor(by, t.Every); gy <= floor(by+n-1, t.Every); gy++ {
		for gx := floor(bx, t.Every); gx <= floor(bx+n-1, t.Every); gx++ {
			s := g.site(gx, gy)
			if s == nil || bx > s.X+s.reach || by > s.Y+s.reach || bx+n <= s.X-s.reach || by+n <= s.Y-s.reach {
				continue
			}
			for y := max(0, s.Y-s.reach-by); y < min(n, s.Y+s.reach+1-by); y++ {
				for x := max(0, s.X-s.reach-bx); x < min(n, s.X+s.reach+1-bx); x++ {
					s.column(bx+x-s.X, by+y-s.Y, x, y, tops[y*n+x], g.Spec.Sea, out)
				}
			}
			for i := range s.put {
				if p := &s.put[i]; !hard || !p.soft {
					g.stamp(p.s, p.turn, p.x-bx, p.y-by, p.z, p.soft, out)
				}
			}
		}
	}
}

// column paves one column and builds what it has of the wall. dx, dy are
// from the town's middle, x, y in the chunk.
func (s *Site) column(dx, dy, x, y, top, sea int, out *[sim.ChunkVoxels]sim.Mat) {
	if top > sea {
		p := &out[sim.Index(x, y, top)]
		switch *s.at(dx, dy) {
		case street:
			*p = s.Street.Mat
		case lane:
			*p = s.Lanes.Mat
		case square:
			*p = s.Paved
		}
	}
	w := &s.Wall
	d := off(dx, dy)
	if w.High == 0 || d > s.Radius*inTown || d <= (s.Radius-w.Thick)*inTown {
		return
	}
	from, to := s.High-2, s.High+w.High
	if half := w.Gate / 2; s.Ways > 0 && max(dy, -dy) <= half || s.Ways > 1 && max(dx, -dx) <= half {
		from = s.High + min(12, w.High-2) + 1
	}
	if d > (s.Radius-1)*inTown && (dx+dy)&2 != 0 {
		to += 2
	}
	for z := max(1, from); z <= min(to, sim.Height-1); z++ {
		out[sim.Index(x, y, z)] = w.Mat
	}
}

// Reach is how wide a square a town needs.
func (t *Town) Reach(skirt int) int { return 2 * (t.Radius + moat + skirt) }
