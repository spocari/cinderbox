// What the world is made of. Every number here is a starting point: change it,
// press F5 in the game, look again. docs/SCRIPTING.md explains each word.
//
// Chances are for one voxel in one step; there are 30 steps a second.
// Tags: burns (fire takes it), melts (lava and fire turn it to water),
// dissolves (acid eats it).

// ---- Ground ----

material("grass", {
	kind: "solid", hardness: 0.8, reach: 3, breaks: "loose soil", tags: ["burns", "dissolves"],
	colors: ["#5f9e3a", "#6aab40", "#578f36", "#74b548"], ash: "soil", tinder: 0.03,
});
material("soil", {
	kind: "solid", hardness: 0.8, reach: 3, breaks: "loose soil", tags: ["dissolves"],
	colors: ["#7a5636", "#70502f", "#84603d"],
});
material("loose soil", {
	kind: "powder", density: 170, hardness: 0.5, fall: 2, slide: 0.35, tags: ["dissolves"],
	colors: ["#8a6440", "#7d5936", "#936d48"],
});
material("stone", {
	kind: "solid", points: 0.04, hardness: 2.4, reach: 16, grip: 4, breaks: "gravel", tags: ["dissolves"],
	colors: ["#83858c", "#7a7c84", "#8c8e95", "#75777f"],
});
material("gravel", {
	kind: "powder", density: 200, hardness: 0.8, fall: 2, slide: 0.4, tags: ["dissolves"],
	colors: ["#92949b", "#84868d", "#a0a2a8"],
});
material("beach", {
	kind: "solid", hardness: 0.6, reach: 2, breaks: "sand", tags: ["dissolves"],
	colors: ["#dcc888", "#d4bf7e", "#e4d294"],
});
material("sand", {
	kind: "powder", density: 180, hardness: 0.4, fall: 2, slide: 1, tags: ["dissolves"],
	colors: ["#e0cc8c", "#d6c080", "#ead89a"],
});
material("glass", {
	kind: "solid", points: 0.05, hardness: 0.5, reach: 10, grip: 0.5, breaks: "sand", alpha: 0.45,
	colors: ["#bfe6e4", "#cdeeea"],
});
material("snowpack", {
	kind: "solid", hardness: 0.3, reach: 3, breaks: "snow", tags: ["melts"],
	colors: ["#f2f6fb", "#e8eff8", "#fafcff"],
});
material("snow", {
	kind: "powder", density: 60, hardness: 0.2, slide: 0.3, move: 1, tags: ["melts"],
	colors: ["#f4f8fd", "#eaf1f9"],
});
material("ice", {
	kind: "solid", hardness: 1, reach: 9, breaks: "snow", alpha: 0.75, tags: ["melts"],
	colors: ["#a8d8f0", "#b8e2f6", "#9ccfeb"],
});

// ---- Wood and what grows ----

material("wood", {
	kind: "solid", points: 0.03, hardness: 1.4, reach: 18, grip: 40, breaks: "splinters", tags: ["burns", "dissolves"],
	colors: ["#7b5230", "#6e482a", "#865b37"], ash: "burning wood", tinder: 0.02,
});
material("planks", {
	kind: "solid", points: 0.03, hardness: 1.1, reach: 16, grip: 15, breaks: "splinters", tags: ["burns", "dissolves"],
	colors: ["#b98a55", "#ae7f4b", "#c4965f"], ash: "burning wood", tinder: 0.03,
});
material("splinters", {
	kind: "powder", density: 90, hardness: 0.3, fall: 2, slide: 0.3, tags: ["burns", "dissolves"],
	colors: ["#8f6a45", "#a27a50"], ash: "burning wood", tinder: 0.05,
});
material("burning wood", {
	kind: "solid", hardness: 0.6, reach: 14, grip: 10, breaks: "embers", glow: 0.75,
	decay: 0.006, into: "air", or: "charcoal", orChance: 0.35, emit: "fire", emitChance: 0.1,
	colors: ["#c4501c", "#e07a28", "#8c3414", "#f0a040"],
});
material("charcoal", {
	kind: "powder", density: 95, hardness: 0.3, slide: 0.5, tags: ["burns"],
	colors: ["#2c2826", "#38332f"], ash: "embers", tinder: 0.01,
});
material("embers", {
	kind: "powder", density: 95, hardness: 0.1, slide: 0.6, glow: 0.9,
	decay: 0.02, into: "air", or: "charcoal", orChance: 0.1, emit: "fire", emitChance: 0.06,
	colors: ["#ff8a30", "#ff6a1c", "#ffb048"],
});
material("leaves", {
	kind: "solid", hardness: 0.2, reach: 18, grip: 0.2, breaks: "leaf litter", tags: ["burns", "dissolves"],
	colors: ["#3f7d34", "#4a8c3c", "#37702e", "#5a9a44"], ash: "fire", tinder: 0.1,
});
material("leaf litter", {
	kind: "powder", density: 40, hardness: 0.1, slide: 0.5, decay: 0.004, tags: ["burns"],
	colors: ["#6d8a38", "#8a7a34"], ash: "fire", tinder: 0.15,
});
material("vine", {
	kind: "solid", hardness: 0.3, reach: 40, breaks: "leaf litter", tags: ["burns", "dissolves"],
	colors: ["#2f9a4c", "#3cae58", "#268a42"], ash: "fire", tinder: 0.06,
});

// ---- Built ----

material("brick", {
	kind: "solid", points: 0.04, hardness: 2, reach: 14, grip: 3, breaks: "gravel",
	colors: ["#a4553f", "#984b37", "#ae6048"],
});
material("tnt", {
	kind: "solid", hardness: 0.2, reach: 6, breaks: "black powder", colors: ["#d23c34", "#c4342c", "#e8e0d0"],
});
material("black powder", {
	kind: "powder", density: 160, hardness: 0.1, fall: 2, slide: 0.8, colors: ["#3a3a42", "#2e2e36", "#46464e"],
});
// Found underground. Fire or lava sets it off, and it sets off the next.
material("firestone", {
	kind: "solid", hardness: 1.5, reach: 12, breaks: "black powder", glow: 0.35, colors: ["#e0562c", "#b8402a", "#f07a3c"],
});

// ---- Liquids ----

material("water", {
	kind: "liquid", density: 100, fall: 2, flow: 5, wander: 16, alpha: 0.55, colors: ["#3f86d8", "#3a7ed0", "#468ee0"],
});
material("oil", {
	kind: "liquid", density: 80, fall: 2, flow: 3, wander: 14, move: 0.6, alpha: 0.85, tags: ["burns"],
	colors: ["#3b2f2a", "#443730"], ash: "fire", tinder: 0.35,
});
material("acid", {
	kind: "liquid", density: 105, fall: 2, flow: 4, wander: 12, alpha: 0.7, glow: 0.4, colors: ["#9be82c", "#aef23e"],
});
material("lava", {
	kind: "liquid", density: 190, flow: 2, wander: 3, move: 0.12, glow: 1, colors: ["#ff6a14", "#ff8a1e", "#f0500c", "#ffa030"],
});

// ---- Gases ----

material("fire", {
	kind: "gas", density: 3, move: 0.45, glow: 1, alpha: 0.85, decay: 0.09, into: "air", or: "smoke", orChance: 0.3,
	colors: ["#ffb52e", "#ff8a1e", "#ffd75a", "#ff6414"],
});
material("smoke", {
	kind: "gas", density: 2, move: 0.55, alpha: 0.3, decay: 0.012, colors: ["#5a5654", "#4c4846", "#686462"],
});
material("steam", {
	kind: "gas", density: 1, move: 0.7, alpha: 0.28, decay: 0.012, into: "air", or: "water", orChance: 0.3,
	colors: ["#e6eef4", "#d8e4ec"],
});
material("ash cloud", {
	kind: "gas", density: 2, move: 0.12, alpha: 0.8, decay: 0.009, into: "air", or: "smoke", orChance: 0.5,
	colors: ["#6a625c", "#5a524e", "#7c736b", "#8a7f74"],
});
// A bolt of it lasts a few steps.
material("lightning", {
	kind: "gas", density: 1, move: 0, glow: 1, decay: 0.15, colors: ["#e8f0ff", "#b8d0ff"],
});

// ---- Towns ----

material("path", {
	kind: "solid", hardness: 0.9, reach: 3, breaks: "loose soil", tags: ["dissolves"],
	colors: ["#a58a5e", "#9b8056", "#ae9468", "#94794f"],
});
material("cobble", {
	kind: "solid", points: 0.04, hardness: 2, reach: 8, breaks: "gravel", tags: ["dissolves"],
	colors: ["#8b8983", "#7c7a75", "#979590", "#706e6a"],
});
material("plaster", {
	kind: "solid", points: 0.03, hardness: 0.9, reach: 14, grip: 4, breaks: "sand", tags: ["dissolves"],
	colors: ["#e6dcc4", "#ddd2b8", "#ece4d0"],
});
material("roof tiles", {
	kind: "solid", points: 0.04, hardness: 1.2, reach: 16, grip: 3, breaks: "gravel",
	colors: ["#b5533a", "#a64a33", "#c15f43", "#983f2c"],
});
material("slate", {
	kind: "solid", points: 0.04, hardness: 1.5, reach: 16, grip: 3, breaks: "gravel",
	colors: ["#50607a", "#475670", "#5a6b86"],
});
material("thatch", {
	kind: "solid", points: 0.02, hardness: 0.4, reach: 16, grip: 2, breaks: "leaf litter", tags: ["burns", "dissolves"],
	colors: ["#c9a552", "#bd9846", "#d4b264", "#b08b3e"], ash: "fire", tinder: 0.1,
});
material("red cloth", {
	kind: "solid", points: 0.03, hardness: 0.2, reach: 16, grip: 0.5, breaks: "splinters", tags: ["burns", "dissolves"],
	colors: ["#c23b3b", "#b43434", "#cc4848"], ash: "fire", tinder: 0.12,
});
material("blue cloth", {
	kind: "solid", points: 0.03, hardness: 0.2, reach: 16, grip: 0.5, breaks: "splinters", tags: ["burns", "dissolves"],
	colors: ["#3f68b8", "#385ea8", "#4a75c6"], ash: "fire", tinder: 0.12,
});
material("canvas", {
	kind: "solid", points: 0.03, hardness: 0.2, reach: 16, grip: 0.5, breaks: "splinters", tags: ["burns", "dissolves"],
	colors: ["#d8ccae", "#cfc2a2", "#e0d6bc"], ash: "fire", tinder: 0.12,
});
material("wheat", {
	kind: "solid", hardness: 0.1, reach: 4, breaks: "leaf litter", tags: ["burns", "dissolves"],
	colors: ["#d9b84a", "#cda93c", "#e3c65e"], ash: "fire", tinder: 0.15,
});
// It holds a flame: whoever breaks one has embers about.
material("lamp", {
	kind: "solid", points: 0.5, hardness: 0.3, reach: 6, grip: 0.5, breaks: "embers", glow: 0.95,
	colors: ["#ffd27a", "#ffc860"],
});

// ---- Wizards ----

// Walls that take some breaking. A blast has to spend a lot on them.
material("warded stone", {
	kind: "solid", points: 0.08, hardness: 9, reach: 16, grip: 4, breaks: "gravel",
	colors: ["#5a4a7a", "#514270", "#645386", "#4a3c68"],
});
material("arcane crystal", {
	kind: "solid", points: 0.5, hardness: 1, reach: 12, grip: 1, breaks: "sand", glow: 0.9, alpha: 0.9,
	colors: ["#5ee6ff", "#8af0ff", "#46c8f4"],
});
// What a black hole looks like. It is drawn anew each step and doesn't stay.
material("nothing", {
	kind: "gas", density: 255, move: 0, decay: 0.12, colors: ["#050308", "#08050c"],
});
material("event horizon", {
	kind: "gas", density: 254, move: 0, glow: 0.12, decay: 0.25, colors: ["#ff9a3c", "#ffd08a", "#b46cff", "#8a48ff"],
});

// ---- Forest, mountains and desert (55-regions.js) ----

material("forest floor", {
	kind: "solid", hardness: 0.8, reach: 3, breaks: "loose soil", tags: ["burns", "dissolves"],
	colors: ["#5d5a34", "#6b5a38", "#4f5a30", "#64512f"], ash: "soil", tinder: 0.03,
});
material("needles", {
	kind: "solid", hardness: 0.2, reach: 18, grip: 0.2, breaks: "leaf litter", tags: ["burns", "dissolves"],
	colors: ["#1f5238", "#265c3e", "#1a4731", "#2f6a48"], ash: "fire", tinder: 0.12,
});
// The desert's ground: sand that has settled, so that dunes lie still.
material("dune", {
	kind: "solid", hardness: 0.5, reach: 2, breaks: "sand", tags: ["dissolves"],
	colors: ["#e2b872", "#dab068", "#e8c07c", "#d6a860"],
});
material("sandstone", {
	kind: "solid", points: 0.04, hardness: 1.8, reach: 16, grip: 4, breaks: "sand", tags: ["dissolves"],
	colors: ["#c89a5c", "#be9054", "#d2a566", "#b8884c"],
});
material("cactus", {
	kind: "solid", hardness: 0.4, reach: 12, grip: 3, breaks: "leaf litter", tags: ["dissolves"],
	colors: ["#4c8a4a", "#437d43", "#579655"],
});
material("gold", {
	kind: "solid", points: 0.8, hardness: 1.4, reach: 12, grip: 6, breaks: "gravel", glow: 0.25,
	colors: ["#f4c430", "#e8b420", "#ffd75a"],
});
