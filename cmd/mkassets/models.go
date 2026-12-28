package main

import "math"

// Models are 16 voxels square and drawn at half the size of the world's: a
// player 9 voxels tall in the world is 18 here.
const size = 16

func models() []stack {
	return []stack{
		{"wizard", []anim{
			{"idle", 300, []*grid{wizard(0, 0, 0), wizard(0, 0, 0.35)}},
			{"walk", 90, []*grid{wizard(1, 0, 0), wizard(0, 0, 0.3), wizard(-1, 0, 0), wizard(0, 0, 0.3)}},
			{"cast", 120, []*grid{wizard(0, 1, 0), wizard(0, 1, 0.3)}},
		}},
		{"fireball", []anim{{"idle", 60, []*grid{flame(0), flame(1), flame(2)}}}},
		{"frost", []anim{{"idle", 80, []*grid{crystal(0), crystal(1)}}}},
		{"bomb", []anim{{"idle", 120, []*grid{bomb(0), bomb(1)}}}},
		{"meteor", []anim{{"idle", 70, []*grid{meteor(0), meteor(1)}}}},
	}
}

func wizard(step, cast int, bob float64) *grid {
	g := newGrid(size, 26)
	robe, trim, skin := hex(0x4a4fb0), hex(0xf0c860), hex(0xe8b890)
	hat, beard, boot, wood := hex(0x3a3f98), hex(0xe8e8ee), hex(0x5a3c28), hex(0x8a5c34)
	s := float64(step)
	g.box(boot, 1.6*s+0.4, -1.6, 3, 2, 0, 1.9)
	g.box(boot, -1.6*s+0.4, 1.6, 3, 2, 0, 1.9)
	g.cone(robe, 0, 0, 4.1, 2.7, 1.5, 10+bob)
	g.cone(trim, 0, 0, 4.3, 4.2, 1.5, 2.6)
	g.cone(trim, 0, 0, 3.3, 3.2, 6+bob, 7+bob)
	g.ball(skin, 0.3, 0, 12+bob, 2.4, 2.3, 2.3)
	g.box(beard, 2, 0, 2, 3, 8.4+bob, 11.4+bob)
	g.box(hex(0x202028), 2.6, -1, 1, 1, 12+bob, 13+bob)
	g.box(hex(0x202028), 2.6, 1, 1, 1, 12+bob, 13+bob)
	g.cone(hat, 0, 0, 4.4, 4.2, 13.6+bob, 14.6+bob)
	g.cone(trim, 0, 0, 2.9, 2.8, 14.6+bob, 15.6+bob)
	for z := 15.6; z < 22; z++ {
		k := (z - 15.6) / 6
		g.cone(hat, -k*k*2.5, 0, 2.7*(1-k)+0.5, 2.7*(1-k)+0.4, z+bob, z+1+bob)
	}
	if cast == 1 {
		g.box(robe, 2.6, 3, 4, 2, 7+bob, 9+bob)
		g.box(robe, 2.6, -3, 4, 2, 7+bob, 9+bob)
		g.box(wood, 5, 3, 1, 1, 2, 17)
		g.ball(hex(0xffd75a), 5, 3, 18, 1.7, 1.7, 1.7)
	} else {
		g.box(robe, 0.6+s*0.8, 3.6, 3, 2, 5+bob, 9+bob)
		g.box(robe, 0.6-s*0.8, -3.6, 3, 2, 5+bob, 9+bob)
		g.box(wood, 2.2, 4.4, 1, 1, 0, 15)
		g.ball(hex(0x8ce0ff), 2.2, 4.4, 16, 1.5, 1.5, 1.5)
	}
	return g
}

func flame(n int) *grid {
	g := newGrid(size, 16)
	k := float64(n)
	g.ball(hex(0xd8401c), -1.5-0.3*k, 0.4*(k-1), 8, 5.6, 4.6, 4.6)
	g.ball(hex(0xff8a1e), 0, 0, 8+0.3*k, 4.4, 3.9, 3.9)
	g.ball(hex(0xffe070), 1, 0, 8, 3, 2.8+0.2*k, 2.8)
	return g
}

func crystal(n int) *grid {
	g := newGrid(size, 16)
	g.ball(hex(0x6ac0ee), 0, 0, 8, 4.6, 2.2, 2.2)
	g.ball(hex(0xa8e4ff), 0, 0, 8, 2, 4.2-float64(n), 2)
	g.ball(hex(0xf0faff), 0, 0, 8, 2, 2, 4.2-float64(n))
	return g
}

func bomb(n int) *grid {
	g := newGrid(size, 16)
	g.ball(hex(0x34343e), 0, 0, 6, 4.6, 4.6, 4.6)
	g.ball(hex(0x8a8a98), 1.6, -1.6, 8.6, 1.4, 1.4, 1.2)
	g.box(hex(0xb09060), 0, 0, 1, 1, 10, 13)
	c := hex(0xffd75a)
	if n == 1 {
		c = hex(0xff6a1c)
	}
	g.ball(c, 0, 0, 14, 1.4, 1.4, 1.4)
	return g
}

func meteor(n int) *grid {
	g := newGrid(size, 16)
	g.fill(hex(0x5a4a44), func(x, y, z float64) bool {
		r := 5.4 + 0.8*math.Sin(x*1.7+y*2.3) + 0.6*math.Sin(z*2.1+x)
		return x*x+y*y+(z-8)*(z-8) <= r*r
	})
	g.fill(hex([]uint32{0xff6a1c, 0xffa030}[n]), func(x, y, z float64) bool {
		return x*x+y*y+(z-8)*(z-8) <= 40 && math.Sin(x*1.3+z*1.9)*math.Sin(y*1.7-z) > 0.45
	})
	return g
}
