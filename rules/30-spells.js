// What the player can do. cast({ to, from, first }) runs when the button goes
// down, and again every `every` seconds while it is held; `to` is the place
// pointed at, `from` the caster's hands, `first` true the first time.
// Icons are 12 by 12, one letter a pixel, `.` empty.

const up = (p, n) => ({ x: p.x, y: p.y, z: p.z + n });
const near = (p, r) => ({ x: p.x + game.between(-r, r), y: p.y + game.between(-r, r), z: p.z });

// pour drops voxels of a material around a place from a little above it.
const pour = (what, n, r) => ({ to }) => {
	for (let i = 0; i < n; i++) game.fling(up(near(to, r), game.between(9, 13)), { x: 0, y: 0, z: -20 }, what);
};

spell({
	name: "Fireball", hint: "Blows a hole and sets fire", every: 0.35,
	colors: { r: "#d8401c", o: "#ff8a1e", y: "#ffd75a", w: "#fff4d0" },
	icon: ["........rr..", "......rroo..", "....rrooo...", "...rooyoo.r.", "..rooyyyoor.", ".rooyywyyoo.", ".royywwwyoo.", ".royywwwyor.", ".rooywwyyo..", "..rooyyyor..", "...roooor...", "....rrrr...."],
	cast({ from, to }) {
		game.sound("fireball", from);
		game.shoot({
			from, to, speed: 75, drop: 25, size: 2.6, color: "#ff9a30", glow: 9, model: "fireball",
			step(p) { game.fling(p, { x: game.between(-6, 6), y: game.between(-6, 6), z: 3 }, game.random() < 0.6 ? "fire" : "smoke"); },
			hit(p) { game.blast(p, 10, { throw: 0.35, fill: "fire", fillChance: 0.3 }); },
		});
	},
});

spell({
	name: "Water", hint: "Pours water; it flows, floods and puts fires out", every: 0.034,
	colors: { b: "#2c62b8", c: "#4a94e8", w: "#cfe8ff" },
	icon: [".....cc.....", ".....cc.....", "....cccc....", "....cccb....", "...ccccb....", "...cwcccb...", "..cwwccccb..", "..cwcccccb..", "..cwcccccb..", "..cccccccb..", "...cccccb...", "....bbbb...."],
	cast: pour("water", 12, 2.5),
});

spell({
	name: "Dig", hint: "Takes voxels away", every: 0.1,
	colors: { w: "#8a6238", g: "#c8ccd4", d: "#8c9098" },
	icon: [".......ggd..", "......ggggd.", ".......wgggd", "......www.gd", ".....www..gd", "....www...g.", "...www......", "..www.......", ".www........", "www.........", "ww..........", "............"],
	cast({ to }) {
		if (game.ball(to, 3, "air") > 0) game.sound("dig", to, 0.7);
	},
});

spell({
	name: "Bomb", hint: "Bounces, waits, then makes a big hole", every: 0,
	colors: { k: "#2a2a32", g: "#50505c", w: "#e8e8f0", y: "#ffd75a", b: "#a08050" },
	icon: [".........y..", "........by.y", ".......b..y.", "....kkkb....", "...kkkkk....", "..kwgkkkk...", ".kwgkkkkkk..", ".kgkkkkkkk..", ".kkkkkkkkk..", "..kkkkkkk...", "...kkkkk....", "............"],
	cast({ from, to }) {
		game.shoot({
			from, to, speed: 45, drop: 60, size: 2.2, color: "#40404c", fuse: 2.2, model: "bomb",
			hit(p) { game.blast(p, 14, { throw: 0.45, fill: "fire", fillChance: 0.12 }); },
		});
	},
});

spell({
	name: "Frost", hint: "Freezes water, puts out fire, turns lava to stone", every: 0.4,
	colors: { c: "#8fd4f4", w: "#f0faff", b: "#4a9ad0" },
	icon: [".....ww.....", "..c..ww..c..", "...c.ww.c...", "....cwwc....", ".....ww.....", "wwwwwbbwwwww", "wwwwwbbwwwww", ".....ww.....", "....cwwc....", "...c.ww.c...", "..c..ww..c..", ".....ww....."],
	cast({ from, to }) {
		game.sound("frost", from);
		game.shoot({
			from, to, speed: 90, size: 2, color: "#a8e4ff", glow: 6, model: "frost",
			hit(p) {
				game.change(p, 9, { water: "ice", fire: "air", lava: "stone", "burning wood": "charcoal", embers: "charcoal", steam: "snow" });
				game.ball(p, 5, "snow", { where: "air", chance: 0.15 });
				game.flash(p, 14, "#a8e4ff");
				game.sound("freeze", p);
			},
		});
	},
});

spell({
	name: "Lava", hint: "Pours lava; it burns, melts and hardens in water", every: 0.034,
	colors: { r: "#c83a0c", o: "#ff7a18", y: "#ffc040" },
	icon: ["..oooooooo..", ".oyyyyyyyyo.", "..ooyyyyoo..", "....oyyo....", "....oyyo....", "....oyyr....", "....oyyr....", "...ooyyor...", "..oyyyyyor..", ".oyyoyyyyor.", "rooyyyoyyoor", "rrrrrrrrrrrr"],
	cast: pour("lava", 6, 2),
});

spell({
	name: "Acid", hint: "Pours acid; it eats ground, wood and stone", every: 0.034,
	colors: { g: "#7cc41c", l: "#b8f444", w: "#e8e8f0", d: "#4c8010" },
	icon: ["....wwww....", ".....ww.....", ".....ww.....", ".....ww.....", "....w..w....", "...w....w...", "..w..l...w..", "..wllgllgw..", ".wlglllgllw.", ".wgllgllldw.", ".wddgddgddw.", "..wwwwwwww.."],
	cast: pour("acid", 6, 2),
});

spell({
	name: "Sand", hint: "Pours sand; lava turns it to glass", every: 0.034,
	colors: { s: "#e0cc8c", d: "#b89c58", w: "#fff0c0" },
	icon: [".....s......", "......s.....", ".....s......", "......s.....", ".....ss.....", ".....wsd....", "....wssd....", "...wssssd...", "..wsssssdd..", ".wssssssssd.", "wssssssssddd", "dddddddddddd"],
	cast: pour("sand", 12, 2.5),
});

spell({
	name: "Oil", hint: "Pours oil; it floats on water and burns", every: 0.034,
	colors: { k: "#2c2420", b: "#54443a", r: "#c23a2c", w: "#e8d8c0" },
	icon: ["...rrrrrr...", "..rwrrrrrr..", "..rrrrrrrr..", "..rrwwwwrr..", "..rrwkkwrr..", "..rrwkkwrr..", "..rrwwwwrr..", "..rrrrrrrr..", "..rrrrrrrr..", "..rwrrrrrr..", "...rrrrrr...", "............"],
	cast: pour("oil", 10, 2.5),
});

spell({
	name: "TNT", hint: "Places TNT. Fire sets it off", every: 0.2,
	colors: { r: "#d23c34", d: "#982820", w: "#f0e8d8", k: "#403830", y: "#ffd75a" },
	icon: [".......y....", "......k.y...", ".....k......", "..rrdrrdrr..", "..rrdrrdrr..", "..wwwwwwww..", "..wkwkwkkw..", "..wwwwwwww..", "..rrdrrdrr..", "..rrdrrdrr..", "..rrdrrdrr..", "............"],
	cast({ to }) {
		const p = up(to, 1);
		game.box({ x: p.x - 1, y: p.y - 1, z: p.z }, { x: p.x + 1, y: p.y + 1, z: p.z + 2 }, "tnt", { where: "air" });
		game.sound("place", p);
	},
});

spell({
	name: "Wall", hint: "Builds brick", every: 0.06,
	colors: { r: "#a4553f", l: "#c06a50", m: "#d8c8b0" },
	icon: ["............", "llllmllllmll", "rrrrmrrrrmrr", "mmmmmmmmmmmm", "llmllllmllll", "rrmrrrrmrrrr", "mmmmmmmmmmmm", "llllmllllmll", "rrrrmrrrrmrr", "mmmmmmmmmmmm", "llmllllmllll", "rrmrrrrmrrrr"],
	cast({ to, first }) {
		game.box({ x: to.x - 1, y: to.y - 1, z: to.z + 1 }, { x: to.x + 1, y: to.y + 1, z: to.z + 8 }, "brick", { where: "air" });
		if (first) game.sound("place", to);
	},
});

spell({
	name: "Vine", hint: "Plants a vine. It drinks water and grows", every: 0.2,
	colors: { g: "#2f9a4c", l: "#5cce78", b: "#7b5230" },
	icon: ["..ll....ll..", ".lggl..lggl.", ".lgggllgggl.", "..lgggggl...", "...llgl.....", ".ll..g..ll..", "lggl.g.lggl.", "lggglglgggl.", ".lllggglll..", ".....g......", "....bgb.....", "...bbbbb...."],
	cast({ to }) { game.ball(up(to, 1), 1.5, "vine", { where: "air" }); game.sound("place", to, 0.6); },
});

spell({
	name: "Rain", hint: "Rains for ten seconds", every: 0,
	colors: { g: "#8c96a4", l: "#b8c2d0", b: "#4a94e8" },
	icon: ["....lllll...", "..llllllll..", ".lllllllllg.", "lllllllllggg", "lllllllggggg", ".gggggggggg.", "..b...b...b.", ".b...b...b..", "...b...b...b", "..b...b...b.", ".b...b...b..", "............"],
	cast({ to }) {
		game.repeat(300, 1 / 30, () => {
			for (let i = 0; i < 14; i++) game.fling({ ...near(to, 26), z: 60 }, { x: 0, y: 0, z: -40 }, "water");
		});
	},
});

spell({
	name: "Meteors", hint: "Look out", every: 0,
	colors: { r: "#d8401c", o: "#ff8a1e", y: "#ffd75a", k: "#5a4a44" },
	icon: ["y.........y.", ".y...y...y..", ".oy...o.oy..", "..oo...oo...", "..roo..roo..", "...rkk..rkk.", "...kkk..kkk.", "....k....k..", "..y.........", "...o........", "...rkk......", "....kk......"],
	cast({ to }) {
		game.repeat(9, 0.3, () => {
			const p = near(to, 18);
			game.shoot({
				from: { x: p.x - 28, y: p.y - 10, z: 90 }, to: { ...p, z: Math.max(1, game.top(p.x, p.y)) }, speed: 95, size: 3.4, color: "#ff8030", glow: 12, model: "meteor",
				step(q) { game.fling(q, { x: 0, y: 0, z: 2 }, "fire"); },
				hit(q) { game.blast(q, 10, { throw: 0.4, fill: "fire", fillChance: 0.25 }); game.ball(q, 2, "lava", { where: "air", chance: 0.6 }); },
			});
		});
	},
});
