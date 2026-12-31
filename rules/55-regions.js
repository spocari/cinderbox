// What stands in the regions of the Wildlands (40-worlds.js): pine forest,
// mountains and desert, with the lost temples. Added after the towns, so that
// everything drawn before looks as it did.

// ---- Pine forest ----

// conifer is a trunk with skirts of needles, the lowest at height `from`.
const conifer = (g, h, from, wide, thick) => {
	g.cone({ x: 0, y: 0, z: 0 }, thick, 0.8, h - 1, "wood");
	const rows = Math.ceil((h - from) / 4);
	for (let k = 0; k < rows; k++)
		g.cone({ x: 0, y: 0, z: from + k * 4 }, Math.max(1.6, wide * (1 - k / rows)), 0.7, 6, "needles", { where: "air" });
};

thing("great pine", {
	variants: 6, size: [19, 19, 42], sink: 3, soft: true,
	build(g) { conifer(g, roll(g, 28, 36), roll(g, 10, 14), g.between(6.5, 8.4), 1.9); },
});

thing("fir", {
	variants: 8, size: [15, 15, 28], sink: 3, soft: true,
	build(g) { conifer(g, roll(g, 13, 22), 6, g.between(4.4, 6.4), 1.3); },
});

thing("fallen trunk", {
	variants: 4, size: [21, 7, 5], sink: 1, soft: true,
	build(g, n) {
		const l = 5 + n;
		g.box({ x: -l, y: -1, z: 0 }, { x: l, y: 1, z: 2 }, "wood");
		for (const y of [-1, 1]) g.box({ x: -l, y, z: 2 }, { x: l, y, z: 2 }, "air");
		g.box({ x: -l + 2, y: 0, z: 3 }, { x: l - 3, y: 0, z: 3 }, "vine", { chance: 0.6 }); // moss
	},
});

thing("log pile", {
	variants: 3, size: [13, 9, 9], sink: 1,
	build(g, n) {
		for (let k = 0; k < 2 + n % 2; k++) g.box({ x: -6, y: k - 3, z: k * 2 }, { x: 6, y: 3 - k, z: k * 2 + 1 }, "wood");
	},
});

// ---- Mountains ----

thing("crag", {
	variants: 6, size: [19, 19, 26], sink: 5, soft: true,
	build(g) {
		g.cone({ x: 0, y: 0, z: 0 }, g.between(5, 7.5), 0.8, roll(g, 15, 25), "stone");
		for (let i = 0; i < 3; i++)
			g.cone({ x: roll(g, -4, 4), y: roll(g, -4, 4), z: 0 }, g.between(2.5, 4), 0.7, roll(g, 9, 17), "stone");
	},
});

thing("cairn", {
	variants: 3, size: [7, 7, 9], sink: 1, soft: true,
	build(g, n) { g.cone({ x: 0, y: 0, z: 0 }, 2.8, 0.8, 5 + n, "cobble"); },
});

// ---- Desert ----

thing("cactus", {
	variants: 6, size: [11, 11, 15], sink: 2, soft: true,
	build(g, n) {
		const h = roll(g, 8, 13);
		g.box({ x: 0, y: 0, z: 0 }, { x: 1, y: 1, z: h }, "cactus");
		for (let i = 0; i < n % 3; i++) { // arms, out and up
			const s = i ? -1 : 1, z = roll(g, 4, 6), x = s > 0 ? 4 : -3;
			g.box({ x: Math.min(0, x), y: 0, z }, { x: Math.max(1, x), y: 0, z }, "cactus");
			g.box({ x, y: 0, z }, { x, y: 0, z: z + roll(g, 2, 4) }, "cactus");
		}
	},
});

thing("palm", {
	variants: 6, size: [15, 15, 20], sink: 3, soft: true,
	build(g) {
		const h = roll(g, 13, 17);
		g.cone({ x: 0, y: 0, z: 0 }, 1.3, 1, h, "wood");
		for (const [dx, dy] of [[1, 0], [-1, 0], [0, 1], [0, -1]]) for (let i = 0; i <= 6; i++) {
			const z = h + 1 - Math.floor(i * i / 9); // each frond bends down
			g.box({ x: dx * i, y: dy * i, z: z - 1 }, { x: dx * i, y: dy * i, z }, "leaves", { where: "air" });
			if (i < 6) g.box({ x: dx * i - dy, y: dy * i - dx, z }, { x: dx * i + dy, y: dy * i + dx, z }, "leaves", { where: "air" });
		}
		g.ball({ x: 0, y: 0, z: h + 1 }, 2, "leaves", { where: "air" });
	},
});

thing("desert rock", {
	variants: 5, size: [17, 17, 18], sink: 4, soft: true,
	build(g) { // worn thin below, with a cap
		const h = roll(g, 9, 13);
		g.cone({ x: 0, y: 0, z: 0 }, g.between(4, 6), 2.4, h, "sandstone");
		g.cone({ x: 0, y: 0, z: h }, g.between(3.6, 5), g.between(2.5, 4), 3, "sandstone");
	},
});

thing("obelisk", {
	variants: 1, size: [5, 5, 24], sink: 2,
	build(g) {
		g.box({ x: -2, y: -2, z: 0 }, { x: 2, y: 2, z: 3 }, "sandstone");
		g.box({ x: -1, y: -1, z: 4 }, { x: 1, y: 1, z: 20 }, "sandstone");
		g.box({ x: 0, y: 0, z: 21 }, { x: 0, y: 0, z: 22 }, "gold");
	},
});

thing("broken columns", {
	variants: 5, size: [19, 13, 15], sink: 3,
	build(g) {
		g.box({ x: -8, y: -5, z: 0 }, { x: 8, y: 5, z: 2 }, "sandstone");
		for (const x of [-6, 0, 6]) for (const y of [-3, 3]) g.cone({ x, y, z: 3 }, 1.5, 1.5, roll(g, 2, 11), "sandstone");
	},
});

// Steps players can walk up on all four sides, a way in below on each, and a
// shrine on top.
thing("lost temple", {
	variants: 1, size: [31, 31, 36], sink: 2,
	build(g) {
		const f = 2, tiers = 6;
		g.box({ x: -15, y: -15, z: 0 }, { x: 15, y: 15, z: f - 1 }, "sandstone");
		for (let i = 0; i < tiers; i++) {
			const r = 15 - i * 2;
			g.box({ x: -r, y: -r, z: f + i * 3 }, { x: r, y: r, z: f + i * 3 + 2 }, "sandstone");
		}
		// The chamber and the four passages to it.
		g.box({ x: -6, y: -6, z: f }, { x: 6, y: 6, z: f + 10 }, "air");
		g.box({ x: -15, y: -2, z: f }, { x: 15, y: 2, z: f + 9 }, "air");
		g.box({ x: -2, y: -15, z: f }, { x: 2, y: 15, z: f + 9 }, "air");
		g.box({ x: -1, y: -1, z: f }, { x: 1, y: 1, z: f + 2 }, "sandstone");
		g.box({ x: 0, y: 0, z: f + 3 }, { x: 0, y: 0, z: f + 5 }, "gold");
		g.box({ x: -1, y: 0, z: f + 4 }, { x: 1, y: 0, z: f + 4 }, "gold");
		for (const x of [-5, 5]) for (const y of [-5, 5]) g.box({ x, y, z: f }, { x, y, z: f + 1 }, "lamp");
		// The shrine.
		const s = f + tiers * 3;
		for (const x of [-4, 4]) for (const y of [-4, 4]) g.box({ x, y, z: s }, { x, y, z: s + 9 }, "sandstone");
		g.box({ x: -5, y: -5, z: s + 10 }, { x: 5, y: 5, z: s + 11 }, "sandstone");
		g.box({ x: -3, y: -3, z: s + 12 }, { x: 3, y: 3, z: s + 12 }, "sandstone");
		g.box({ x: -1, y: -1, z: s + 13 }, { x: 1, y: 1, z: s + 14 }, "gold");
		g.box({ x: 0, y: 0, z: s }, { x: 0, y: 0, z: s + 2 }, "gold");
	},
});

// adobe draws a house with a flat roof one can stand on.
const adobe = (g, w, d, wall, awning) => {
	const f = 2, t = f + 11;
	g.box({ x: -w, y: -d, z: 0 }, { x: w, y: d, z: f - 1 }, "sandstone");
	g.box({ x: -w, y: -d, z: f }, { x: w, y: d, z: t + 2 }, wall);
	g.box({ x: -w + 1, y: -d + 1, z: f }, { x: w - 1, y: d - 1, z: t - 1 }, "air");
	g.box({ x: -w + 1, y: -d + 1, z: t }, { x: w - 1, y: d - 1, z: t }, "planks");
	g.box({ x: -w + 1, y: -d + 1, z: t + 1 }, { x: w - 1, y: d - 1, z: t + 2 }, "air");
	for (let x = -w + 2; x <= w - 2; x += 3) g.box({ x, y: -d - 1, z: t }, { x, y: -d - 1, z: t }, "wood"); // beams
	g.box({ x: -2, y: -d, z: f }, { x: 2, y: -d, z: f + 9 }, "air");
	for (const x of [-w, w]) g.box({ x, y: -1, z: f + 5 }, { x, y: 1, z: f + 7 }, "air");
	g.box({ x: 3 - w, y: d - 1, z: f + 5 }, { x: 3 - w, y: d - 1, z: f + 5 }, "lamp");
	if (awning) g.box({ x: -w + 1, y: d - 4, z: t + 3 }, { x: w - 1, y: d, z: t + 3 }, awning);
};

thing("adobe house", {
	variants: 6, size: [17, 19, 17], sink: 2,
	build(g, n) { adobe(g, 6 + n % 2, 6 + n % 3, n % 2 ? "sandstone" : "plaster", [null, "red cloth", "blue cloth"][n % 3]); },
});

thing("adobe hall", {
	variants: 2, size: [25, 23, 29], sink: 2,
	build(g, n) {
		adobe(g, 11, 9, n ? "plaster" : "sandstone", null);
		g.box({ x: -6, y: -5, z: 14 }, { x: 6, y: 7, z: 23 }, "plaster"); // a second storey, set back
		g.box({ x: -5, y: -4, z: 14 }, { x: 5, y: 6, z: 22 }, "air");
		g.box({ x: -2, y: -5, z: 14 }, { x: 2, y: -5, z: 22 }, "air");
		g.ball({ x: 0, y: 1, z: 23 }, 4.4, "gold", { where: "air" });
	},
});

// ---- Their towns ----

town("lumber camp", {
	share: 4, radius: 46, ways: 1, gap: 5, in: ["pine forest"],
	street: { material: "path", wide: 5, wander: 3 },
	square: { half: 10, material: "path", thing: "camp fire" },
	houses: [{ thing: "hut", least: 3 }, { thing: "tent", most: 3, share: 0.5 }],
	along: [{ thing: "lamp post", every: 24 }],
	yards: [{ thing: "log pile", count: 14 }, { thing: "crates", count: 6 }],
});

town("lost temple", {
	share: 7, radius: 54, ways: 2, gap: 6, in: ["desert"],
	street: { material: "sandstone", wide: 7 },
	square: { half: 20, material: "sandstone", thing: "lost temple" },
	wall: { material: "sandstone", high: 7, thick: 3, gate: 9 },
	houses: [],
	along: [{ thing: "obelisk", every: 13 }],
	yards: [{ thing: "broken columns", count: 8 }, { thing: "palm", count: 8, from: 0.4 }],
});

town("desert town", {
	share: 5, radius: 88, ways: 2, gap: 4, in: ["desert"],
	street: { material: "path", wide: 7, wander: 4 },
	lanes: { material: "path", wide: 5, wander: 4, apart: 52 },
	square: { half: 24, material: "sandstone", thing: "well" },
	houses: [
		{ thing: "adobe hall", least: 1, most: 3, share: 0.4, to: 0.6 },
		{ thing: "adobe house", share: 5, least: 6 },
	],
	along: [{ thing: "lamp post", every: 30 }],
	yards: [{ thing: "palm", count: 22, from: 0.25 }, { thing: "crates", count: 14 }],
	stalls: { thing: "stall", count: 14 },
});
