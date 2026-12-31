// The second row: the same tools on a scale that changes the map. X turns
// between the rows. blast() reaches further than 28 by growing over several
// steps; shower() is for more voxels than fling() should send one by one.

// ahead is the direction from one place to another, level and 1 long.
const ahead = (from, to) => {
	const x = to.x - from.x, y = to.y - from.y, l = Math.hypot(x, y) || 1;
	return { x: x / l, y: y / l };
};
const ground = (p) => ({ ...p, z: Math.max(1, game.top(p.x, p.y)) });
const still = { x: 0, y: 0, z: 0 };

// Solids come loose where the ground is shaken.
const loosen = { stone: "gravel", soil: "loose soil", grass: "loose soil", beach: "sand", dune: "sand", sandstone: "sand", "forest floor": "loose soil", planks: "splinters", wood: "splinters", brick: "gravel" };

// dump drops balls of a material from the sky.
const dump = (what, r, times, sound) => ({ to }) => {
	game.repeat(times, 0.7, (n) => {
		const p = n ? near(to, r * 0.7) : to;
		game.ball({ ...p, z: Math.min(62 - r, game.top(p.x, p.y) + r + 6) }, r, what, { where: "air" });
		game.sound(sound, p);
	});
};

// weather lets something fall over a wide place for some seconds.
const weather = (what, r, n, seconds, each) => ({ to }) => {
	game.repeat(seconds * 30, 1 / 30, (i) => {
		game.shower({ ...to, z: 62 }, r, n, what);
		if (each) each(to, i);
	});
};

spell({
	name: "Nuke", hint: "Falls, then takes the hill with it. Stand well back", row: 1, every: 0,
	colors: { y: "#ffd23c", k: "#26262c", d: "#b8901c" },
	icon: ["...yyyyyy...", "..yyyyyyyy..", ".ykkyyyykky.", "ykkkkyykkkky", "ykkkkyykkkky", "yykkykkykkyy", "yyyyykkyyyyy", "yyyykyykyyyy", "yyyykkkkyyyy", ".yykkkkkkyd.", "..yykkkkyd..", "...yydddd..."],
	cast({ to }) {
		game.shoot({
			from: { x: to.x, y: to.y, z: 110 }, to, speed: 70, size: 7, color: "#40404c", model: "bomb",
			hit(p) {
				game.flash(p, 260, "#fff6e0");
				game.blast(p, 72, { force: 2.6, throw: 0.025, fill: "fire", fillChance: 0.03, boil: 0.8 });
				// The cloud: a stem, and a cap that rolls out at the top.
				game.repeat(60, 0.08, (n) => {
					const h = Math.min(54, p.z + 2 + n * 1.2);
					game.ball({ ...p, z: h - 4 }, 6, "ash cloud", { where: "air", chance: 0.7 });
					if (n < 30) game.ball({ ...p, z: h }, 5, "fire", { where: "air", chance: 0.5 });
					if (h > 42) for (let i = 0; i < 7; i++) {
						const a = game.between(0, 2 * Math.PI), r = Math.min(27, (n - 8) * 0.7);
						game.ball({ x: p.x + r * Math.cos(a), y: p.y + r * Math.sin(a), z: h }, 7, "ash cloud", { where: "air", chance: 0.75 });
					}
				});
			},
		});
	},
});

spell({
	name: "Airstrike", hint: "A row of bombs, onwards from where you point", row: 1, every: 0,
	colors: { g: "#7c8a78", d: "#566254", r: "#d8401c", y: "#ffd75a" },
	icon: [".....gg.....", ".....gg.....", "....gggg....", "gggggggggggg", "dggggggggggd", "....gggg....", ".....gg.....", "...gggggg...", "............", ".y...y...y..", "rrr.rrr.rrr.", ".r...r...r.."],
	cast({ from, to }) {
		const d = ahead(from, to);
		game.repeat(16, 0.14, (n) => {
			const p = near({ x: to.x + d.x * n * 8, y: to.y + d.y * n * 8, z: 0 }, 3);
			game.shoot({
				from: { x: p.x - d.x * 30, y: p.y - d.y * 30, z: 100 }, to: ground(p), speed: 110, size: 2.6, color: "#40404c", model: "bomb",
				hit(q) { game.blast(q, 13, { throw: 0.3, fill: "fire", fillChance: 0.15 }); },
			});
		});
	},
});

spell({
	name: "Cluster bomb", hint: "Bursts into sixteen more", row: 1, every: 0,
	colors: { k: "#2a2a32", g: "#50505c", w: "#e8e8f0", y: "#ffd75a", r: "#d8401c" },
	icon: ["..y......y..", ".kkk....kkk.", ".kwk.yy.kwk.", ".kkk.kk.kkk.", "....kkkk....", "..rkkwkkkr..", "..rkkkkkkr..", "....kkkk....", ".kkk.kk.kkk.", ".kwk.rr.kwk.", ".kkk....kkk.", "..y......y.."],
	cast({ from, to }) {
		game.shoot({
			from, to, speed: 50, drop: 60, size: 3, color: "#40404c", fuse: 1.6, model: "bomb",
			hit(p) {
				game.blast(p, 8, { throw: 0.4, fill: "fire", fillChance: 0.1 });
				for (let i = 0; i < 16; i++) {
					const a = i * Math.PI / 8, r = i % 2 ? 26 : 14;
					game.shoot({
						from: up(p, 3), to: { x: p.x + r * Math.cos(a), y: p.y + r * Math.sin(a), z: p.z }, speed: 26, drop: 60, size: 1.6, color: "#40404c", fuse: game.between(1.1, 2.2), model: "bomb",
						hit(q) { game.blast(q, 10, { throw: 0.35, fill: "fire", fillChance: 0.15 }); },
					});
				}
			},
		});
	},
});

spell({
	name: "Asteroid", hint: "One big one. Leaves a crater of lava", row: 1, every: 0,
	colors: { r: "#d8401c", o: "#ff8a1e", y: "#ffd75a", k: "#5a4a44", d: "#3c302c" },
	icon: ["yy.o........", "yoo.oo......", ".ooooooo....", "o.oorrkkkk..", ".ooorkkkdkk.", "..orkkkkkkkk", "..orkdkkkkkk", "..orkkkkddkk", "...rkkkkddkk", "....kkdkkkkk", ".....kkkkkk.", "......kkkk.."],
	cast({ to }) {
		game.sound("wave", to);
		game.shoot({
			from: { x: to.x - 60, y: to.y - 24, z: 150 }, to: ground(to), speed: 85, size: 13, color: "#ff8030", glow: 40, model: "meteor",
			step(q) { game.shower(q, 6, 12, "fire", still); game.shower(q, 5, 5, "smoke", still); },
			hit(q) {
				game.flash(q, 170, "#ffc890");
				game.blast(q, 46, { force: 1.5, throw: 0.06, fill: "fire", fillChance: 0.05, boil: 0.4 });
				game.after(1, () => { for (let i = 0; i < 6; i++) { const p = near(q, 9); game.ball(up(ground(p), 3), 5, "lava", { where: "air" }); } });
			},
		});
	},
});

spell({
	name: "Volcano", hint: "Raises a mountain, then it erupts", row: 1, every: 0,
	colors: { r: "#d8401c", o: "#ff8a1e", y: "#ffd75a", k: "#6a5a54", d: "#4a3c38" },
	icon: ["..y...o...y.", "...o.yy..o..", "....oyyo....", "..o..yy..o..", "....koyk....", "....kook....", "...kkordk...", "...kkordd...", "..kkkorkdd..", ".kkkkkrkkdd.", ".kkkkkkkkdd.", "kkkkkkkkkddd"],
	cast({ to }) {
		const p = ground(to), h = Math.min(26, 60 - p.z), z0 = p.z - 6;
		game.sound("quake", p);
		game.repeat(h, 0.1, (k) => {
			// A ring of rock higher each time, open in the middle.
			const r = 30 * (1 - k / (h + 9));
			game.cone({ ...p, z: k ? p.z + k : z0 }, r, r - 1, k ? 1 : 7, "stone", { where: "air" });
			game.cone({ ...p, z: p.z + k }, 3, 3, 1, "lava");
			game.shake(p, 90);
		});
		const top = { ...p, z: p.z + h };
		game.after(h / 10, () => {
			game.blast(up(top, 1), 9, { throw: 0.6, fill: "fire", fillChance: 0.3 });
			game.repeat(420, 1 / 30, (n) => {
				for (let i = 0; i < 5; i++) game.fling(up(near(top, 2), 3), { x: game.between(-16, 16), y: game.between(-16, 16), z: game.between(20, 46) }, "lava");
				if (n % 4 === 0) game.ball(up(top, 3), 4, n % 8 ? "ash cloud" : "fire", { where: "air", chance: 0.5 });
				if (n % 35 === 0) {
					const q = near(p, 60);
					game.sound("blast", top, 0.7);
					game.shoot({
						from: up(top, 4), to: ground(q), speed: 45, drop: 60, size: 3, color: "#ff8030", glow: 10, model: "meteor",
						step(s) { game.fling(s, still, "fire"); },
						hit(s) { game.blast(s, 8, { throw: 0.4, fill: "fire", fillChance: 0.3 }); game.ball(s, 2, "lava", { where: "air" }); },
					});
				}
			});
		});
	},
});

spell({
	name: "Earthquake", hint: "Tears the ground open and brings buildings down", row: 1, every: 0,
	colors: { g: "#6aab40", b: "#7a5636", k: "#1c1410", d: "#5a3c22" },
	icon: ["gggggkkggggg", "ggggkkgggggg", "gggggkkggggg", "bbbbbbkkbbbb", "bbbbbkkkbbbb", "bbbbkkkbbbbb", "ddddkkkddddd", "dddddkkkdddd", "ddddddkkdddd", "dddddkkddddd", "dddddkkddddd", "dddddkdddddd"],
	cast({ to }) {
		const turn = game.between(0, Math.PI);
		const cracks = [0, 1, 2, 3, 4].map((i) => ({ x: to.x, y: to.y, a: turn + i * 2 * Math.PI / 5 }));
		game.repeat(110, 1 / 30, (n) => {
			if (n % 25 === 0) game.sound("quake", to, 0.8);
			game.shake(to, 100);
			for (const c of cracks) {
				c.a += game.between(-0.45, 0.45);
				c.x += Math.cos(c.a) * 0.8;
				c.y += Math.sin(c.a) * 0.8;
				const w = 3.4 * (1 - n / 130), z = game.top(c.x, c.y);
				game.box({ x: c.x - w, y: c.y - w, z: Math.max(2, z - 22 + n / 8) }, { x: c.x + w, y: c.y + w, z: z + 1 }, "air");
				if (n % 6 === 0) game.change({ x: c.x, y: c.y, z }, 7, loosen, 0.35);
			}
			// What stands about loses its hold.
			for (let i = 0; i < 3; i++) game.change(ground(near(to, 70)), 7, loosen, 0.45);
		});
	},
});

spell({
	name: "Firestorm", hint: "Embers rain and everything burns", row: 1, every: 0,
	colors: { r: "#d8401c", o: "#ff8a1e", y: "#ffd75a", k: "#4c4846" },
	icon: ["..kkkkkkkk..", ".kkkkkkkkkk.", "kkkkkkkkkkkk", ".kkkkkkkkkk.", "..o...y...o.", ".r..o...r...", "...r..o...y.", ".y...r...o..", "o.r....y....", "oo..r.oo..r.", "yoo.ooyo.oo.", "ryyoryyyoyyr"],
	cast: weather("embers", 55, 45, 14, (to, i) => {
		if (i % 40 === 0) game.sound("fireball", to, 0.8);
		if (i % 5 === 0) game.change(ground(near(to, 50)), 6, { leaves: "fire", needles: "fire", planks: "burning wood", wood: "burning wood" }, 0.12);
	}),
});

spell({
	name: "Lake", hint: "Drops a lake on it", row: 1, every: 0,
	colors: { b: "#2c62b8", c: "#4a94e8", w: "#cfe8ff" },
	icon: ["...cccccc...", "..cwwccccc..", ".cwwcccccccb", ".cwcccccccb.", ".ccccccccbb.", "..ccccccbb..", "...bbbbbb...", "............", "..w..w..w...", ".cc.cccc.cc.", "cccccccccccc", "bbbbbbbbbbbb"],
	cast: dump("water", 20, 4, "wave"),
});

spell({
	name: "Tidal wave", hint: "Rolls from you to where you point, and on", row: 1, every: 0,
	colors: { b: "#2c62b8", c: "#4a94e8", w: "#e8f6ff" },
	icon: ["....wwww....", "..wwccccw...", ".wcccccccw..", ".wccb..wccw.", "wccb.....ww.", "wccb........", "wccbb.......", "wcccbb......", "ccccbbb.....", "cccccbbbb..w", "cccccccbbbbb", "bbbbbbbbbbbb"],
	cast({ from, to }) {
		const d = ahead(from, to), wide = 40, crest = from.z + 7;
		game.sound("wave", to);
		game.repeat(110, 1 / 30, (n) => {
			const at = 12 + n * 1.3, x = from.x + d.x * at, y = from.y + d.y * at;
			const high = crest - n / 14; // it loses height on its way
			for (let i = -wide; i <= wide; i += 2) {
				const px = x - d.y * i, py = y + d.x * i, z = game.top(px, py) + 1;
				const edge = high - 8 * (i / wide) ** 2;
				if (z <= edge) game.box({ x: px - 1, y: py - 1, z }, { x: px + 1, y: py + 1, z: edge }, "water", { where: "air" });
			}
			if (n % 3 === 0) for (let i = -30; i <= 30; i += 12) {
				const p = { x: x - d.y * i, y: y + d.x * i, z: high - 4 };
				game.change(p, 6, { leaves: "leaf litter", needles: "leaf litter", planks: "splinters", wood: "splinters", grass: "loose soil" }, 0.12);
				game.push(p, 9, 30);
			}
			if (n % 45 === 20) game.sound("wave", { x, y, z: high });
		});
	},
});

spell({
	name: "Storm", hint: "Half a minute of cloudburst and lightning", row: 1, every: 0,
	colors: { g: "#5c6674", l: "#8c96a4", y: "#ffe45a", b: "#4a94e8" },
	icon: ["....lllll...", "..llllllll..", ".lllllllllg.", "llllllgggggg", "gggggggggggg", ".gggyygggg..", ".b.yy..b..b.", "b.yyyy..b..b", "....yy.b..b.", ".b.yy.b..b..", "b..y.b..b..b", "............"],
	cast: weather("water", 75, 110, 30, (to, i) => {
		if (i % 20 !== 10 || game.random() < 0.3) return;
		const p = ground(near(to, 60));
		let x = p.x, y = p.y;
		for (let z = p.z + 1; z < 64; z++) { // a bolt, from the ground up
			game.box({ x, y, z }, { x: x + 1, y, z }, "lightning", { where: "air" });
			x += game.between(-1.2, 1.2);
			y += game.between(-1.2, 1.2);
		}
		game.flash(up(p, 12), 90, "#cfe0ff");
		game.sound("thunder", p, 1.5);
		game.blast(p, 6, { throw: 0.5, fill: "fire", fillChance: 0.5 });
	}),
});

spell({
	name: "Blizzard", hint: "Buries the land in snow and freezes water", row: 1, every: 0,
	colors: { w: "#f4faff", c: "#a8d8f0", l: "#c8d4e0" },
	icon: ["...llllll...", ".llllllllll.", "llllllllllll", "............", ".w...w...w..", "...w...w...w", ".w...w...w..", "...w...w...w", "w....w......", "..www..www..", "wwwwwwwwwwww", "cwwwcwwwwcww"],
	cast: weather("snow", 65, 80, 25, (to, i) => {
		if (i % 3 === 0) game.change(ground(near(to, 62)), 6, { water: "ice", fire: "smoke", "burning wood": "charcoal", embers: "charcoal" }, 0.6);
		if (i % 60 === 0) game.sound("frost", to, 0.7);
	}),
});

spell({
	name: "Lava flood", hint: "Drops lava by the ton", row: 1, every: 0,
	colors: { r: "#c83a0c", o: "#ff7a18", y: "#ffc040" },
	icon: ["...oooooo...", "..oyyooooo..", ".oyyoooooor.", ".oyooooooor.", ".ooooooooor.", "..oooooorr..", "...rrrrrr...", "............", "..y..y..y...", ".oo.oooo.oo.", "oooooooooooo", "rrrrrrrrrrrr"],
	cast: dump("lava", 13, 4, "quake"),
});

spell({
	name: "Acid rain", hint: "Eats the land from above", row: 1, every: 0,
	colors: { g: "#5c6c4c", l: "#7c8c64", a: "#aef23e" },
	icon: ["....lllll...", "..llllllll..", ".lllllllllg.", "lllllllllggg", "lllllllggggg", ".gggggggggg.", "..a...a...a.", ".a...a...a..", "...a...a...a", "..a...a...a.", ".a...a...a..", "............"],
	cast: weather("acid", 45, 40, 15),
});

spell({
	name: "Dune", hint: "Drops a desert on it", row: 1, every: 0,
	colors: { s: "#e0cc8c", d: "#b89c58", w: "#fff0c0" },
	icon: ["....s..s....", "..s..ss..s..", "...ssssss...", "..s.ssss.s..", ".....ss.....", "....wss.....", "...wsssd....", "..wsssssdd..", ".wsssssssdd.", "wsssssssssdd", "ssssssssdddd", "dddddddddddd"],
	cast: dump("sand", 20, 4, "crumble"),
});
