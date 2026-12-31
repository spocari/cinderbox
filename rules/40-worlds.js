// Things that stand in the world, and the worlds. A thing's build(g, n) draws
// it once for each variant when the game starts; the world generator then
// only copies them, so land is made fast and the same for everyone.

const roll = (g, a, b) => Math.floor(g.between(a, b + 1));

thing("oak", {
	variants: 6, size: [19, 19, 24], sink: 3, soft: true,
	build(g) {
		const h = roll(g, 9, 13);
		g.cone({ x: 0, y: 0, z: 0 }, 1.6, 1.1, h, "wood");
		for (let i = 0; i < 4; i++) {
			const a = { x: roll(g, -3, 3), y: roll(g, -3, 3), z: h + roll(g, -2, 3) };
			g.ball(a, g.between(3.2, 4.6), "leaves", { where: "air", chance: 0.93 });
		}
		g.ball({ x: 0, y: 0, z: h + 1 }, 4.5, "leaves", { where: "air" });
	},
});

thing("pine", {
	variants: 6, size: [15, 15, 30], sink: 3, soft: true,
	build(g) {
		const h = roll(g, 16, 23);
		g.cone({ x: 0, y: 0, z: 0 }, 1.3, 0.8, h - 1, "wood");
		for (let z = 7, k = 0; z < h + 2; z += 3, k++)
			g.cone({ x: 0, y: 0, z }, Math.max(1.5, 5.8 - k * 0.8), 0.7, 5, "leaves", { where: "air" });
	},
});

thing("bush", {
	variants: 4, size: [9, 9, 6], sink: 1, soft: true,
	build(g) { g.ball({ x: 0, y: 0, z: 1 }, g.between(1.6, 3), "leaves"); },
});

thing("boulder", {
	variants: 5, size: [13, 13, 12], sink: 3, soft: true,
	build(g) {
		g.ball({ x: 0, y: 0, z: 3 }, g.between(2.5, 4.5), "stone");
		g.ball({ x: roll(g, -2, 2), y: roll(g, -2, 2), z: 3 }, g.between(2, 3.5), "stone");
	},
});

thing("cabin", {
	variants: 4, size: [21, 21, 24], sink: 6,
	build(g, n) {
		const w = 6 + n % 2, d = 7, f = 6;
		g.box({ x: -w, y: -d, z: 0 }, { x: w, y: d, z: f - 1 }, "stone");
		g.box({ x: -w, y: -d, z: f }, { x: w, y: d, z: f + 8 }, "planks");
		g.box({ x: -w + 1, y: -d + 1, z: f }, { x: w - 1, y: d - 1, z: f + 8 }, "air");
		for (const x of [-w, w]) for (const y of [-d, d]) g.box({ x, y, z: f }, { x, y, z: f + 8 }, "wood");
		g.box({ x: -1, y: -d, z: f }, { x: 1, y: -d, z: f + 5 }, "air");
		for (const y of [-3, 3]) for (const x of [-w, w]) g.box({ x, y: y - 1, z: f + 3 }, { x, y: y + 1, z: f + 5 }, "glass");
		for (let i = 0; i <= w + 1; i++) {
			g.box({ x: -w - 1 + i, y: -d - 1, z: f + 9 + i }, { x: w + 1 - i, y: d + 1, z: f + 9 + i }, "wood", { chance: 1 });
			if (i > 0 && i < w) g.box({ x: -w + i, y: -d + 1, z: f + 8 + i }, { x: w - i, y: d - 1, z: f + 8 + i }, "air");
		}
		if (n > 1) g.box({ x: w - 2, y: d - 2, z: f }, { x: w - 1, y: d - 1, z: f + 1 }, "tnt");
	},
});

thing("tower", {
	variants: 3, size: [17, 17, 40], sink: 6,
	build(g, n) {
		const f = 6, h = 22 + n * 4;
		g.cone({ x: 0, y: 0, z: 0 }, 7, 6.5, f + h, "brick");
		g.cone({ x: 0, y: 0, z: f }, 5, 5, h, "air");
		for (let z = f + 9; z < f + h; z += 9) g.cone({ x: 0, y: 0, z }, 5, 5, 1, "planks");
		g.cone({ x: 0, y: 0, z: f + h }, 7.5, 7.5, 1, "stone");
		for (let a = 0; a < 8; a++) {
			const x = Math.round(7 * Math.cos(a * Math.PI / 4)), y = Math.round(7 * Math.sin(a * Math.PI / 4));
			g.box({ x, y, z: f + h + 1 }, { x, y, z: f + h + 2 }, "stone");
		}
		g.box({ x: -1, y: -8, z: f }, { x: 1, y: -4, z: f + 5 }, "air");
	},
});

const veins = [
	{ material: "firestone", scale: 9, above: 0.72, from: 3, to: 24 },
	{ material: "oil", scale: 14, above: 0.7, from: 3, to: 14 },
	{ material: "charcoal", scale: 11, above: 0.66, from: 4, to: 30 },
	{ material: "water", scale: 16, above: 0.78, from: 8, to: 24 },
];

// The kinds are in 50-towns.js.
const towns = { every: 380, chance: 0.95, skirt: 26, kinds: ["outpost", "small village", "bustling village", "city", "wizard's tower"] };

// Its regions take turns by chance. What stands in them is in 55-regions.js.
// A thing or a town with `in` is only in those.
world({
	name: "Wildlands", hint: "Meadows, pine forests, mountains and deserts with lost temples",
	sea: { height: 17, material: "water", beach: 1 },
	regions: {
		apart: 620, blend: 100,
		kinds: [
			{
				name: "meadows", base: 22, shore: "beach",
				hills: [{ scale: 170, amount: 9 }, { scale: 60, amount: 4 }, { scale: 18, amount: 1.4 }],
				layers: [["grass", 1], ["soil", 3], ["stone"]],
			},
			{
				name: "pine forest", base: 24, shore: "beach",
				hills: [{ scale: 130, amount: 7 }, { scale: 45, amount: 4 }, { scale: 15, amount: 1.5 }],
				layers: [["forest floor", 1], ["soil", 4], ["stone"]],
			},
			{
				name: "mountains", base: 29, shore: "stone",
				hills: [{ scale: 150, amount: 19, ridge: true }, { scale: 55, amount: 8, ridge: true }, { scale: 16, amount: 1.8 }],
				layers: [["grass", 1], ["soil", 1], ["stone"]],
				peaks: [{ height: 33, material: "stone" }, { height: 43, material: "snowpack" }],
			},
			{
				// Its few lakes lie low, with palms around them.
				name: "desert", base: 24, shore: "beach",
				hills: [{ scale: 210, amount: 7 }, { scale: 48, amount: 3.5, ridge: true }],
				layers: [["dune", 5], ["sandstone", 9], ["stone"]],
			},
		],
	},
	caves: { wide: 0.08, apart: 28, material: "lava", upTo: 4 },
	veins,
	towns: { ...towns, kinds: [...towns.kinds, "lumber camp", "lost temple", "desert town"] },
	things: [
		{ thing: "oak", every: 13, chance: 0.6, on: ["grass"], patch: 90, in: ["meadows"] },
		{ thing: "bush", every: 17, chance: 0.4, on: ["grass", "forest floor"], in: ["meadows", "pine forest"] },
		{ thing: "boulder", every: 40, chance: 0.35, on: ["grass", "beach", "forest floor"] },
		{ thing: "great pine", every: 15, chance: 0.75, on: ["forest floor"] },
		{ thing: "fir", every: 9, chance: 0.6, on: ["forest floor"], patch: 60 },
		{ thing: "fir", every: 12, chance: 0.5, on: ["grass"], patch: 60, in: ["mountains"] },
		{ thing: "fallen trunk", every: 34, chance: 0.5, on: ["forest floor"] },
		{ thing: "crag", every: 34, chance: 0.55, on: ["stone", "snowpack"], in: ["mountains"] },
		{ thing: "cairn", every: 60, chance: 0.5, on: ["stone", "snowpack"], in: ["mountains"] },
		{ thing: "cactus", every: 22, chance: 0.5, on: ["dune"], patch: 100 },
		{ thing: "palm", every: 8, chance: 0.6, on: ["beach"], in: ["desert"] },
		{ thing: "desert rock", every: 52, chance: 0.5, on: ["dune"] },
		{ thing: "broken columns", every: 95, chance: 0.6, on: ["dune"] },
		{ thing: "cabin", every: 90, chance: 0.6, on: ["grass", "forest floor"], in: ["meadows", "pine forest"] },
		{ thing: "tower", every: 150, chance: 0.6, on: ["grass", "stone"], in: ["meadows", "mountains"] },
	],
});

world({
	name: "Meadows", hint: "Hills, lakes and woods, villages and cities",
	base: 22, hills: [{ scale: 170, amount: 11 }, { scale: 60, amount: 5 }, { scale: 18, amount: 1.4 }],
	layers: [["grass", 1], ["soil", 3], ["stone"]],
	sea: { height: 17, material: "water", shore: "beach", beach: 1 },
	peaks: { height: 38, material: "snowpack" },
	caves: { wide: 0.08, apart: 28, material: "lava", upTo: 4 },
	veins,
	towns,
	things: [
		{ thing: "oak", every: 13, chance: 0.6, on: ["grass"], patch: 90 },
		{ thing: "bush", every: 17, chance: 0.4, on: ["grass"] },
		{ thing: "boulder", every: 40, chance: 0.35, on: ["grass", "beach"] },
		{ thing: "cabin", every: 90, chance: 0.6, on: ["grass"] },
		{ thing: "tower", every: 150, chance: 0.6, on: ["grass"] },
	],
});

world({
	name: "Highlands", hint: "Ridges, snow and pines, towns in the valleys",
	base: 26, hills: [{ scale: 140, amount: 14, ridge: true }, { scale: 40, amount: 5 }, { scale: 14, amount: 1.2 }],
	layers: [["grass", 1], ["soil", 2], ["stone"]],
	sea: { height: 18, material: "ice", shore: "stone", beach: 1 },
	peaks: { height: 34, material: "snowpack" },
	caves: { wide: 0.09, apart: 26, material: "lava", upTo: 5 },
	veins,
	towns,
	things: [
		{ thing: "pine", every: 10, chance: 0.6, on: ["grass", "snowpack"], patch: 70 },
		{ thing: "boulder", every: 26, chance: 0.5, on: ["grass", "snowpack", "stone"] },
		{ thing: "tower", every: 130, chance: 0.6, on: ["grass", "snowpack"] },
	],
});

world({
	name: "Proving ground", hint: "Flat, for trying things out",
	base: 16, hills: [],
	layers: [["sand", 2], ["stone"]],
	things: [
		{ thing: "cabin", every: 48, chance: 0.7, on: ["sand"] },
		{ thing: "tower", every: 64, chance: 0.6, on: ["sand"] },
	],
});
