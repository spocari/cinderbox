// Destruction mode: who starts a world in it knows only the first spells here.
// The rest are earned. A spell that isn't named is for free play alone.

quest({
	start: ["Fireball", "Water"],

	// Given as soon as the world's points reach `at`. Points are for
	// destroying buildings: each material's `points`.
	points: [
		{ spell: "Dig", at: 50 },
		{ spell: "Wall", at: 120 },
		{ spell: "Sand", at: 200 },
		{ spell: "Vine", at: 300 },
		{ spell: "Frost", at: 450 },
		{ spell: "Bomb", at: 650 },
		{ spell: "Oil", at: 900 },
		{ spell: "TNT", at: 1200 },
		{ spell: "Acid", at: 1600 },
		{ spell: "Lava", at: 2100 },
		{ spell: "Rain", at: 2700 },
		{ spell: "Cluster bomb", at: 3500 },
		{ spell: "Dune", at: 4500 },
		{ spell: "Lake", at: 5500 },
		{ spell: "Blizzard", at: 6500 },
		{ spell: "Storm", at: 8000 },
		{ spell: "Acid rain", at: 9500 },
		{ spell: "Airstrike", at: 11000 },
		{ spell: "Lava flood", at: 13000 },
	],

	// Held in wizard's towers. Each tower destroyed, whichever it is, gives
	// the next, but sealed until the points reach `at`. The last one is
	// victory. All of a small village is worth some 1250, of a bustling one
	// 4600, of a city 15,600, of a tower 600.
	towers: [
		{ spell: "Meteors", at: 1250 },
		{ spell: "Tidal wave", at: 2500 },
		{ spell: "Firestorm", at: 4000 },
		{ spell: "Earthquake", at: 6000 },
		{ spell: "Volcano", at: 8500 },
		{ spell: "Asteroid", at: 11500 },
		{ spell: "Nuke", at: 15000 },
		{ spell: "Black hole", at: 20000 },
	],

	// The points from which players can fly.
	flying: 7000,

	// The part that has to go of a tower for its spell, and of a town until
	// it counts as destroyed.
	tower: 0.6,
	town: 0.5,
});
