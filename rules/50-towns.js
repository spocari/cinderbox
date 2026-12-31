// Towns: outpost, small village, bustling village, city and what wizards keep
// to themselves. First what stands
// in them, then the towns. The worlds that have them are in 40-worlds.js. A
// thing's front, with its door, is its low y side; the town turns it to the
// street.
//
// What a thing looks like depends on what was drawn before it. So add new ones
// at the end: worlds already kept have the old ones in their land.

// ---- Houses ----

const storey = 12; // floor to floor. Players are 9 high

// house draws walls around -w..w, -d..d on a floor at height f, storeys above
// each other with stairs between them, and a gable roof along y.
const house = (g, { w, d, f = 2, floors = 1, wall = "plaster", low = wall, post = "wood", roof = "thatch", base = "cobble", chimney = false }) => {
	g.box({ x: -w, y: -d, z: 0 }, { x: w, y: d, z: f - 1 }, base);
	g.box({ x: -w + 1, y: -d + 1, z: f - 1 }, { x: w - 1, y: d - 1, z: f - 1 }, "planks");
	for (let s = 0; s < floors; s++) {
		const z = f + s * storey, t = z + storey - 1;
		g.box({ x: -w, y: -d, z }, { x: w, y: d, z: t }, s ? wall : low);
		g.box({ x: -w + 1, y: -d + 1, z }, { x: w - 1, y: d - 1, z: t - 1 }, "air");
		g.box({ x: -w + 1, y: -d + 1, z: t }, { x: w - 1, y: d - 1, z: t }, "planks");
		for (const x of [-w, w]) for (const y of [-d, d]) g.box({ x, y, z }, { x, y, z: t }, post);
		for (const y of [-d, d]) g.box({ x: -w, y, z: t }, { x: w, y, z: t }, post);
		for (const x of [-w, w]) g.box({ x, y: -d, z: t }, { x, y: d, z: t }, post);
		for (const x of [-w, w]) for (let y = -d + 4; y <= d - 4; y += 6)
			g.box({ x, y: y - 1, z: z + 4 }, { x, y: y + 1, z: z + 7 }, "glass");
		for (const y of [-d, d]) for (const x of [-w + 3, w - 3])
			if (s || y > 0 || w > 7) g.box({ x: x - 1, y, z: z + 4 }, { x: x + (w > 6 ? 1 : 0), y, z: z + 7 }, "glass");
	}
	for (let s = 0; s + 1 < floors; s++) { // steps of 3, which players walk up
		const z = f + s * storey, a = s % 2 ? -1 : 1;
		for (let i = 0; i < 3; i++)
			g.box({ x: a > 0 ? -w + 1 + i * 4 : w - 4 - i * 4, y: d - 5, z }, { x: a > 0 ? -w + 4 + i * 4 : w - 1 - i * 4, y: d - 1, z: z + 2 + i * 3 }, "planks");
		g.box({ x: a > 0 ? -w + 1 : w - 12, y: d - 5, z: z + storey - 1 }, { x: a > 0 ? -w + 12 : w - 1, y: d - 1, z: z + storey - 1 }, "air");
		// Room for the head of who is about to take the first step.
		g.box({ x: a > 0 ? -w + 1 : w - 5, y: d - 9, z: z + storey - 1 }, { x: a > 0 ? -w + 5 : w - 1, y: d - 6, z: z + storey - 1 }, "air");
	}
	g.box({ x: -2, y: -d, z: f }, { x: 2, y: -d, z: f + 9 }, "air");
	g.box({ x: 3 - w, y: d - 1, z: f + 5 }, { x: 3 - w, y: d - 1, z: f + 5 }, "lamp");
	gable(g, w, d, f + floors * storey, roof, wall);
	if (chimney) g.box({ x: w - 2, y: 2, z: f + floors * storey }, { x: w - 1, y: 3, z: f + floors * storey + w + 2 }, "brick");
};

// gable puts a roof on walls that end below z.
const gable = (g, w, d, z, roof, wall) => {
	for (let h = w + 1; h >= 0; h--, z++) {
		g.box({ x: -h, y: -d - 1, z }, { x: h, y: d + 1, z }, roof);
		if (h > 2) {
			g.box({ x: 2 - h, y: -d - 1, z }, { x: h - 2, y: d + 1, z }, "air");
			for (const y of [-d, d]) g.box({ x: 2 - h, y, z }, { x: h - 2, y, z }, wall);
		}
	}
};

const pickOne = (g, l) => l[Math.floor(g.random() * l.length)];

thing("hut", {
	variants: 4, size: [15, 15, 22], sink: 2,
	build(g, n) { house(g, { w: 6, d: 6, wall: "planks", base: "wood", roof: "thatch" }); },
});

thing("cottage", {
	variants: 6, size: [17, 19, 24], sink: 2,
	build(g, n) { house(g, { w: 7, d: 8, wall: n % 3 ? "plaster" : "planks", low: n % 2 ? "stone" : undefined, chimney: n % 2 === 0 }); },
});

thing("timber house", {
	variants: 8, size: [19, 19, 37], sink: 2,
	build(g, n) { house(g, { w: 8, d: 8, floors: 2, low: n % 2 ? "stone" : "plaster", roof: n % 4 === 3 ? "thatch" : "roof tiles", chimney: n % 3 > 0 }); },
});

thing("town house", {
	variants: 8, size: [17, 21, 36], sink: 2,
	build(g, n) {
		house(g, { w: 7, d: 9, floors: 2, wall: pickOne(g, ["brick", "plaster", "plaster", "stone"]), low: pickOne(g, ["brick", "stone"]), roof: n % 2 ? "slate" : "roof tiles", chimney: true });
	},
});

thing("great house", {
	variants: 4, size: [27, 23, 41], sink: 2,
	build(g, n) {
		house(g, { w: 12, d: 10, floors: 2, wall: n % 2 ? "brick" : "plaster", low: "stone", roof: n % 2 ? "slate" : "roof tiles", chimney: true });
	},
});

thing("inn", {
	variants: 2, size: [25, 23, 40], sink: 2,
	build(g) {
		house(g, { w: 11, d: 9, floors: 2, low: "stone", roof: "roof tiles", chimney: true });
		g.box({ x: -6, y: -3, z: 2 }, { x: 6, y: -2, z: 4 }, "planks"); // the bar
		g.box({ x: 4, y: -11, z: 11 }, { x: 4, y: -10, z: 11 }, "wood"); // the sign
		g.box({ x: 4, y: -11, z: 8 }, { x: 4, y: -11, z: 10 }, "red cloth");
		g.box({ x: -4, y: -10, z: 9 }, { x: -4, y: -10, z: 9 }, "lamp");
	},
});

thing("smithy", {
	variants: 2, size: [19, 17, 23], sink: 2,
	build(g) {
		house(g, { w: 8, d: 7, f: 2, wall: "stone", roof: "roof tiles", chimney: true });
		g.box({ x: -6, y: -7, z: 2 }, { x: 6, y: -7, z: 10 }, "air"); // open to the street
		g.box({ x: 3, y: 2, z: 2 }, { x: 6, y: 5, z: 4 }, "brick");
		g.box({ x: 4, y: 3, z: 4 }, { x: 5, y: 4, z: 4 }, "lamp");
		g.box({ x: -3, y: 0, z: 2 }, { x: -1, y: 0, z: 3 }, "slate"); // the anvil
	},
});

thing("chapel", {
	variants: 2, size: [19, 29, 42], sink: 2,
	build(g) {
		house(g, { w: 8, d: 13, wall: "stone", post: "stone", roof: "slate", base: "stone" });
		g.box({ x: -4, y: -13, z: 2 }, { x: 4, y: -5, z: 30 }, "stone");
		g.box({ x: -3, y: -12, z: 2 }, { x: 3, y: -6, z: 29 }, "air");
		g.box({ x: -2, y: -13, z: 2 }, { x: 2, y: -5, z: 11 }, "air");
		for (const y of [-13, -5]) g.box({ x: -1, y, z: 24 }, { x: 1, y, z: 28 }, "air");
		for (let i = 0; i <= 5; i++) g.box({ x: i - 5, y: i - 14, z: 31 + 2 * i }, { x: 5 - i, y: -4 - i, z: 32 + 2 * i }, "slate", { where: "all" });
		for (let y = 0; y <= 8; y += 4) for (const x of [-4, 4]) g.box({ x: x - 2, y, z: 2 }, { x: x + 2, y, z: 3 }, "wood");
	},
});

thing("cathedral", {
	variants: 1, size: [29, 32, 41], sink: 2,
	build(g) {
		const w = 9, d = 14;
		g.box({ x: -13, y: -15, z: 0 }, { x: 13, y: 14, z: 1 }, "stone");
		g.box({ x: -w, y: -d, z: 2 }, { x: w, y: d, z: 21 }, "stone");
		g.box({ x: -w + 1, y: -d + 1, z: 2 }, { x: w - 1, y: d - 1, z: 21 }, "air");
		gable(g, w, d, 22, "slate", "stone");
		for (const x of [-w, w]) for (let y = -3; y <= 11; y += 7) {
			g.box({ x, y: y - 1, z: 7 }, { x, y: y + 1, z: 17 }, "glass");
			const o = Math.sign(x);
			g.box({ x: x + o, y: y + 3, z: 2 }, { x: x + o * 2, y: y + 4, z: 15 }, "stone"); // buttresses
		}
		for (const x of [-10, 10]) { // two towers
			g.box({ x: x - 3, y: -15, z: 2 }, { x: x + 3, y: -9, z: 30 }, "stone");
			g.box({ x: x - 2, y: -14, z: 2 }, { x: x + 2, y: -10, z: 29 }, "air");
			for (const y of [-15, -9]) g.box({ x: x - 1, y, z: 23 }, { x: x + 1, y, z: 27 }, "air");
			for (let i = 0; i <= 3; i++) g.box({ x: x - 3 + i, y: -15 + i, z: 31 + 3 * i }, { x: x + 3 - i, y: -9 - i, z: 33 + 3 * i }, "slate");
		}
		g.box({ x: -3, y: -14, z: 2 }, { x: 3, y: -14, z: 13 }, "air");
		g.ball({ x: 0, y: -14, z: 23 }, 3.4, "glass", { where: "stuff" });
		for (let y = -4; y <= 8; y += 4) for (const x of [-5, 5]) g.box({ x: x - 2, y, z: 2 }, { x: x + 2, y, z: 3 }, "wood");
		g.box({ x: -2, y: 11, z: 2 }, { x: 2, y: 12, z: 4 }, "plaster");
		for (const x of [-3, 3]) g.box({ x, y: 12, z: 2 }, { x, y: 12, z: 5 }, "lamp");
	},
});

thing("keep", {
	variants: 1, size: [31, 31, 40], sink: 2,
	build(g) {
		g.box({ x: -13, y: -13, z: 0 }, { x: 13, y: 13, z: 28 }, "stone");
		for (let s = 0; s < 2; s++) g.box({ x: -11, y: -11, z: 2 + s * 13 }, { x: 11, y: 11, z: 13 + s * 13 }, "air");
		for (const x of [-6, 6]) for (const y of [-6, 6]) g.box({ x: x - 1, y: y - 1, z: 2 }, { x: x + 1, y: y + 1, z: 28 }, "stone");
		for (let i = 0; i < 4; i++) g.box({ x: -11 + i * 4, y: 8, z: 2 }, { x: -8 + i * 4, y: 11, z: 4 + i * 3 }, "cobble");
		g.box({ x: -11, y: 8, z: 14 }, { x: 1, y: 11, z: 14 }, "air");
		for (let a = -13; a <= 13; a += 4) for (const b of [-13, 13]) {
			g.box({ x: a - 1, y: b, z: 29 }, { x: a, y: b, z: 30 }, "stone");
			g.box({ x: b, y: a - 1, z: 29 }, { x: b, y: a, z: 30 }, "stone");
		}
		for (const x of [-12, 12]) for (const y of [-12, 12]) {
			g.cone({ x, y, z: 0 }, 3.4, 3.4, 34, "stone");
			g.cone({ x, y, z: 34 }, 3.4, 0.5, 6, "slate");
		}
		for (const a of [-6, 0, 6]) for (const b of [-13, 13]) for (const z of [18]) {
			g.box({ x: a, y: b - 1, z }, { x: a, y: b + 1, z: z + 4 }, "air");
			g.box({ x: b - 1, y: a, z }, { x: b + 1, y: a, z: z + 4 }, "air");
		}
		g.box({ x: -3, y: -13, z: 2 }, { x: 3, y: -12, z: 12 }, "air");
		for (const x of [-6, 6]) g.box({ x: x - 1, y: -14, z: 14 }, { x: x + 1, y: -14, z: 26 }, "red cloth");
		for (const x of [-5, 5]) g.box({ x, y: -14, z: 8 }, { x, y: -14, z: 8 }, "lamp");
	},
});

// ---- Smaller things ----

thing("tent", {
	variants: 3, size: [11, 13, 9], sink: 1,
	build(g, n) {
		g.box({ x: -4, y: -5, z: 0 }, { x: 4, y: 5, z: 0 }, "path");
		for (let i = 0; i < 6; i++) {
			g.box({ x: i - 5, y: -5, z: 1 + i }, { x: 5 - i, y: 5, z: 1 + i }, n === 2 ? "red cloth" : "canvas");
			if (i < 4) g.box({ x: i - 3, y: -5, z: 1 + i }, { x: 3 - i, y: 4, z: 1 + i }, "air");
		}
	},
});

thing("watchtower", {
	variants: 1, size: [13, 13, 32], sink: 2,
	build(g) {
		for (const x of [-4, 4]) for (const y of [-4, 4]) g.box({ x, y, z: 0 }, { x, y, z: 27 }, "wood");
		for (const z of [8, 15]) {
			for (const a of [-4, 4]) {
				g.box({ x: -4, y: a, z }, { x: 4, y: a, z }, "wood");
				g.box({ x: a, y: -4, z }, { x: a, y: 4, z }, "wood");
			}
		}
		g.box({ x: -5, y: -5, z: 17 }, { x: 5, y: 5, z: 17 }, "planks");
		for (const a of [-5, 5]) {
			g.box({ x: -5, y: a, z: 18 }, { x: 5, y: a, z: 19 }, "planks");
			g.box({ x: a, y: -5, z: 18 }, { x: a, y: 5, z: 19 }, "planks");
		}
		for (let i = 0; i <= 5; i++) g.box({ x: i - 5, y: i - 5, z: 27 + Math.floor(i / 1.5) }, { x: 5 - i, y: 5 - i, z: 27 + Math.floor(i / 1.5) }, "thatch");
		g.box({ x: 0, y: 0, z: 18 }, { x: 0, y: 0, z: 19 }, "lamp");
	},
});

thing("wall tower", {
	variants: 1, size: [11, 11, 32], sink: 3,
	build(g) {
		g.cone({ x: 0, y: 0, z: 0 }, 5, 5, 23, "stone");
		g.cone({ x: 0, y: 0, z: 23 }, 5.4, 5.4, 2, "cobble");
		g.cone({ x: 0, y: 0, z: 25 }, 5.4, 0.6, 7, "roof tiles");
	},
});

thing("camp fire", {
	variants: 1, size: [7, 7, 4], sink: 1,
	build(g) {
		g.cone({ x: 0, y: 0, z: 0 }, 3, 3, 1, "path");
		g.cone({ x: 0, y: 0, z: 1 }, 2.4, 2.4, 1, "stone");
		g.box({ x: -1, y: 0, z: 1 }, { x: 1, y: 0, z: 2 }, "wood");
		g.box({ x: 0, y: -1, z: 1 }, { x: 0, y: 1, z: 2 }, "wood");
		g.box({ x: 0, y: 0, z: 1 }, { x: 0, y: 0, z: 3 }, "lamp");
	},
});

thing("well", {
	variants: 1, size: [9, 9, 14], sink: 5,
	build(g) {
		g.cone({ x: 0, y: 0, z: 0 }, 3.4, 3.4, 8, "stone");
		g.cone({ x: 0, y: 0, z: 1 }, 2.3, 2.3, 7, "air");
		g.cone({ x: 0, y: 0, z: 1 }, 2.3, 2.3, 4, "water");
		for (const x of [-3, 3]) g.box({ x, y: 0, z: 5 }, { x, y: 0, z: 11 }, "wood");
		for (let i = 0; i < 2; i++) g.box({ x: -4, y: i - 2, z: 11 + i }, { x: 4, y: 2 - i, z: 11 + i }, "thatch");
	},
});

thing("fountain", {
	variants: 1, size: [17, 17, 13], sink: 2,
	build(g) {
		g.cone({ x: 0, y: 0, z: 0 }, 8, 8, 5, "stone");
		g.cone({ x: 0, y: 0, z: 2 }, 6.5, 6.5, 3, "air");
		g.cone({ x: 0, y: 0, z: 2 }, 6.5, 6.5, 2, "water");
		g.cone({ x: 0, y: 0, z: 1 }, 1.6, 1.2, 9, "stone");
		g.cone({ x: 0, y: 0, z: 8 }, 3.2, 3.2, 2, "stone");
		g.cone({ x: 0, y: 0, z: 9 }, 2.3, 2.3, 1, "water");
		g.box({ x: 0, y: 0, z: 9 }, { x: 0, y: 0, z: 12 }, "slate");
	},
});

thing("stall", {
	variants: 6, size: [11, 9, 11], sink: 1,
	build(g, n) {
		g.box({ x: -4, y: -3, z: 0 }, { x: 4, y: 3, z: 0 }, "path");
		for (const x of [-4, 4]) for (const y of [-3, 3]) g.box({ x, y, z: 1 }, { x, y, z: 9 }, "wood");
		g.box({ x: -4, y: -3, z: 1 }, { x: 4, y: -2, z: 3 }, "planks");
		g.box({ x: -3, y: -3, z: 4 }, { x: 3, y: -2, z: 4 }, ["wheat", "leaves", "red cloth"][n % 3], { chance: 0.6 });
		for (let x = -5; x <= 5; x++) g.box({ x, y: -4, z: 10 }, { x, y: 4, z: 10 }, x & 2 ? "canvas" : n % 2 ? "red cloth" : "blue cloth");
	},
});

thing("lamp post", {
	variants: 1, size: [1, 1, 12], sink: 2,
	build(g) {
		g.box({ x: 0, y: 0, z: 0 }, { x: 0, y: 0, z: 9 }, "wood");
		g.box({ x: 0, y: 0, z: 10 }, { x: 0, y: 0, z: 11 }, "lamp");
	},
});

thing("crates", {
	variants: 4, size: [7, 7, 6], sink: 1,
	build(g, n) {
		g.box({ x: -3, y: -3, z: 0 }, { x: 0, y: 0, z: 3 }, "planks");
		g.box({ x: 1, y: -2, z: 0 }, { x: 3, y: 0, z: 2 }, "wood");
		if (n % 2) g.box({ x: -2, y: 1, z: 0 }, { x: 1, y: 3, z: 3 }, "planks");
		if (n > 1) g.box({ x: -3, y: -3, z: 4 }, { x: -1, y: -1, z: 5 }, "wood");
	},
});

thing("haystack", {
	variants: 3, size: [9, 9, 7], sink: 1,
	build(g) { g.cone({ x: 0, y: 0, z: 0 }, g.between(3, 4), 1.2, 7, "wheat"); },
});

thing("field", {
	variants: 4, size: [25, 19, 6], sink: 1,
	build(g, n) {
		g.box({ x: -12, y: -9, z: 0 }, { x: 12, y: 9, z: 0 }, "path");
		for (let y = -7; y <= 7; y += 2) g.box({ x: -10, y, z: 1 }, { x: 10, y, z: n % 2 ? 3 : 1 }, n % 2 ? "wheat" : "leaves", { chance: n % 2 ? 1 : 0.7 });
		for (let x = -12; x <= 12; x += 4) for (const y of [-9, 9]) g.box({ x, y, z: 0 }, { x, y, z: 3 }, "wood");
		for (const y of [-9, 9]) g.box({ x: -12, y, z: 3 }, { x: 12, y, z: 3 }, "wood");
	},
});

// Where a great spell is kept. Narrower in the waist, so it can be toppled.
thing("wizard's tower", {
	variants: 1, size: [23, 23, 43], sink: 3,
	build(g) {
		const f = 3;
		g.cone({ x: 0, y: 0, z: 0 }, 9.4, 9.4, f, "stone");
		g.cone({ x: 0, y: 0, z: f }, 8.2, 6, 24, "warded stone");
		g.cone({ x: 0, y: 0, z: f }, 6.2, 4, 24, "air");
		for (const z of [f + 11, f + 23]) g.cone({ x: 0, y: 0, z }, 6, 6, 1, "planks");
		g.cone({ x: 0, y: 0, z: f + 21 }, 6, 9.4, 4, "warded stone", { where: "air" }); // the study sticks out
		g.cone({ x: 0, y: 0, z: f + 24 }, 9.4, 9.4, 5, "warded stone", { where: "air" });
		g.cone({ x: 0, y: 0, z: f + 24 }, 7.4, 7.4, 5, "air");
		g.cone({ x: 0, y: 0, z: f + 29 }, 10.6, 0.8, 9, "slate");
		g.cone({ x: 0, y: 0, z: f + 38 }, 1, 1, 1, "slate");
		g.ball({ x: 0, y: 0, z: f + 25 }, 2.4, "arcane crystal", { where: "air" });
		for (let a = 0; a < 8; a++) { // lit all round
			const x = Math.round(8.6 * Math.cos(a * Math.PI / 4)), y = Math.round(8.6 * Math.sin(a * Math.PI / 4));
			g.box({ x: x - 1, y: y - 1, z: f + 26 }, { x: x + 1, y: y + 1, z: f + 27 }, "arcane crystal", { where: "stuff" });
		}
		for (const [x, y] of [[7, 0], [-7, 0], [0, 7]]) g.box({ x: x - 1, y: y - 1, z: f + 6 }, { x: x + 1, y: y + 1, z: f + 9 }, "arcane crystal", { where: "stuff" });
		g.box({ x: -2, y: -9, z: f }, { x: 2, y: -4, z: f + 9 }, "air");
	},
});

thing("runestone", {
	variants: 3, size: [3, 3, 11], sink: 2,
	build(g, n) {
		g.box({ x: -1, y: 0, z: 0 }, { x: 1, y: 1, z: 6 + n }, "stone");
		g.box({ x: 0, y: 0, z: 5 }, { x: 0, y: 0, z: 5 + n % 2 }, "arcane crystal");
	},
});

// ---- The towns ----

// Houses named with `least` come first and get the best places; the rest of
// the street fronts is filled by `share`. from and to: 0 the middle, 1 the edge.
town("outpost", {
	share: 4, radius: 34, ways: 1, gap: 4,
	street: { material: "path", wide: 5 },
	square: { half: 9, material: "path", thing: "camp fire" },
	wall: { material: "wood", high: 9, thick: 2, gate: 7 },
	houses: [
		{ thing: "watchtower", least: 1, most: 1 },
		{ thing: "hut", least: 2, most: 2 },
		{ thing: "tent" },
	],
	along: [{ thing: "lamp post", every: 22 }],
	yards: [{ thing: "crates", count: 5 }, { thing: "haystack", count: 1 }],
});

town("small village", {
	share: 4, radius: 80, ways: 2, gap: 9, in: ["meadows", "pine forest", "mountains"],
	street: { material: "path", wide: 5, wander: 5 },
	square: { half: 11, material: "path", thing: "well" },
	houses: [
		{ thing: "cottage", share: 4, least: 4, to: 0.65 },
		{ thing: "hut", share: 2, from: 0.3, to: 0.7 },
	],
	along: [{ thing: "lamp post", every: 40 }],
	yards: [
		{ thing: "field", count: 6, from: 0.4 }, { thing: "haystack", count: 5, from: 0.3 },
		{ thing: "oak", count: 9, from: 0.3 }, { thing: "bush", count: 12 }, { thing: "crates", count: 3 },
	],
});

town("bustling village", {
	share: 3, radius: 112, ways: 2, gap: 4, in: ["meadows"],
	street: { material: "cobble", wide: 7, wander: 4 },
	lanes: { material: "path", wide: 5, wander: 5, apart: 58 },
	square: { half: 31, material: "cobble", thing: "well" },
	houses: [
		{ thing: "chapel", least: 1, most: 1 },
		{ thing: "inn", least: 1, most: 2, share: 0.3 },
		{ thing: "smithy", least: 1, most: 2, share: 0.3 },
		{ thing: "timber house", share: 5, least: 4, to: 0.75 },
		{ thing: "cottage", share: 3, from: 0.4, to: 0.85 },
		{ thing: "hut", from: 0.65, to: 0.85 },
	],
	along: [{ thing: "lamp post", every: 26 }],
	yards: [
		{ thing: "field", count: 7, from: 0.55 }, { thing: "haystack", count: 5, from: 0.5 }, { thing: "crates", count: 14 },
		{ thing: "oak", count: 14, from: 0.35 }, { thing: "bush", count: 16, from: 0.3 },
	],
	stalls: { thing: "stall", count: 20 },
});

town("city", {
	share: 2, radius: 146, ways: 2, gap: 1, in: ["meadows"],
	street: { material: "cobble", wide: 9 },
	lanes: { material: "cobble", wide: 5, apart: 58 },
	square: { half: 34, material: "cobble", thing: "fountain" },
	wall: { material: "stone", high: 15, thick: 5, gate: 11, tower: "wall tower" },
	houses: [
		{ thing: "keep", least: 1, most: 1 },
		{ thing: "cathedral", least: 1, most: 1 },
		{ thing: "great house", least: 4, share: 2, to: 0.6 },
		{ thing: "inn", least: 2, most: 4, share: 0.4 },
		{ thing: "smithy", most: 4, share: 0.4, from: 0.4 },
		{ thing: "chapel", most: 2, share: 0.3, from: 0.5 },
		{ thing: "town house", share: 8 },
		{ thing: "timber house", share: 5, from: 0.4 },
	],
	along: [{ thing: "lamp post", every: 20 }],
	yards: [{ thing: "crates", count: 40 }, { thing: "oak", count: 26, from: 0.25 }, { thing: "bush", count: 40, from: 0.25 }],
	stalls: { thing: "stall", count: 22 },
});

// `holds`: destroying what stands in the middle gives a great spell, in
// destruction mode (60-quest.js).
town("wizard's tower", {
	share: 4, radius: 30, ways: 1, gap: 4, holds: true,
	street: { material: "cobble", wide: 5 },
	square: { half: 14, material: "cobble", thing: "wizard's tower" },
	houses: [],
	along: [{ thing: "runestone", every: 9 }],
	yards: [{ thing: "runestone", count: 10, from: 0.6 }],
});
