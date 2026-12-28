// What materials do to their neighbours. react(a, b, {...}): when a voxel of
// `a` has `b` beside, above or below it, then with `chance` in each step they
// become the reaction's `a` and `b`, or stay what they are if left out.
//
// Put what is rare or restless first (fire, lava, acid): only `a` looks for
// its neighbour, and a voxel that has found one stays awake.

// ---- Fire ----

// `tinder` is how fast a material catches fire, `ash` what it becomes.
for (const hot of ["fire", "lava", "lightning"])
	react(hot, "#burns", (m) => ({ chance: m.tinder ?? 0.05, b: m.ash ?? "fire" }));
react("burning wood", "#burns", (m) => ({ chance: (m.tinder ?? 0.05) / 5, b: m.ash ?? "fire" }));
react("embers", "#burns", (m) => ({ chance: (m.tinder ?? 0.05) / 5, b: m.ash ?? "fire" }));
react("fire", "#melts", { chance: 0.08, a: "steam", b: "water" });

react("fire", "water", { chance: 1, a: "steam" });
react("burning wood", "water", { chance: 0.4, a: "wood", b: "steam" });
react("embers", "water", { chance: 0.5, a: "charcoal", b: "steam" });

for (const hot of ["fire", "lava", "burning wood", "embers", "lightning"]) {
	react(hot, "tnt", { chance: 0.3, b: "fire", blast: 11 });
	react(hot, "black powder", { chance: 0.4, b: "fire", blast: 4 });
	react(hot, "firestone", { chance: 0.2, b: "fire", blast: 9 });
}

// ---- Lava ----

react("lava", "water", { chance: 0.6, a: "stone", b: "steam" });
react("lava", "#melts", { chance: 0.3, a: "stone", b: "steam" });
react("lava", "sand", { chance: 0.05, b: "glass" });

// ---- Acid: each voxel eats one ----

react("acid", "#dissolves", { chance: 0.06, a: "smoke", b: "air" });
react("acid", "water", { chance: 0.02, a: "water" });

// ---- Growing and freezing, slowly ----

react("vine", "water", { chance: 0.05, b: "vine" });
// Slow reactions wait for a random tick, some seconds or minutes, and let the
// world sleep meanwhile. exposed: only with air above b.
react("grass", "soil", { chance: 0.6, b: "grass", exposed: true, slow: true });
react("grass", "loose soil", { chance: 0.6, b: "grass", exposed: true, slow: true });
react("loose soil", "water", { chance: 0.02, a: "soil", slow: true });
react("ice", "water", { chance: 0.1, b: "ice", slow: true, exposed: true });

// ---- What blasts set off by reactions leave behind ----

blasts({ throw: 0.35, fill: "fire", fillChance: 0.18 });
