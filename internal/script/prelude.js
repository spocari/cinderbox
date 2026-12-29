// The script side of the game: what rules/*.js may use. Made from the few
// functions Go gives (host.go). docs/SCRIPTING.md describes it.
"use strict";
(() => {
	const host = globalThis.__host;
	delete globalThis.__host;

	const materials = [], reactions = [], spells = [], things = [], towns = [], worlds = [];
	const timers = [];
	const shots = new Map();
	let nextShot = 1, blastShape = {}, theQuest = null;

	const need = (ok, what) => { if (!ok) throw new TypeError(what); };
	const num = (v, d) => {
		v = v === undefined ? d : +v;
		need(Number.isFinite(v), "a number is missing or isn't one");
		return v;
	};
	const pos = (p) => { need(p && typeof p === "object", "a place {x, y, z} is missing"); return [num(p.x), num(p.y), num(p.z)]; };

	// A mistake in one spell must not stop the game.
	const safely = (what, fn, ...args) => {
		try {
			return fn(...args);
		} catch (e) {
			host.log(what + ": " + (e && e.stack ? e.stack : e));
		}
	};

	// ---- Rules, read once at the start ----

	globalThis.material = (name, m) => { materials.push({ name, tags: [], ...m }); };

	// react("fire", "#burns", { chance, a, b }): what `a` does to a
	// neighbour `b`. A name starting with # is every material with that tag;
	// a function gets the material and gives the reaction, or nothing.
	globalThis.react = (a, b, r) => { reactions.push([a, b, r]); };

	globalThis.blasts = (shape) => { blastShape = shape; };

	globalThis.spell = (s) => {
		need(typeof s.cast === "function", `spell ${s.name} has no cast`);
		spells.push({ every: 0, row: 0, hint: "", icon: [], colors: {}, ...s });
	};

	// thing makes something to strew over a world: build(g, n) draws variant
	// n with the shapes of `game`, its middle at 0, 0 and its lowest layer at
	// height 0.
	globalThis.thing = (name, t) => {
		need(typeof t.build === "function", `thing ${name} has no build`);
		things.push({ name, variants: 1, size: [15, 15, 20], sink: 0, soft: false, ...t });
	};

	// town is a kind of town, for the towns of a world.
	globalThis.town = (name, t) => { towns.push({ name, ...t }); };

	// quest says how spells are come by in destruction mode.
	globalThis.quest = (q) => { theQuest = q; };

	globalThis.world = (w) => { worlds.push(w); };

	const expand = (sel) => {
		if (sel[0] !== "#") return [sel];
		const l = materials.filter((m) => m.tags.includes(sel.slice(1))).map((m) => m.name);
		need(l.length > 0, `no material has the tag ${sel}`);
		return l;
	};

	// ---- The world, for spells; for things, what is being built ----

	const game = {
		get time() { return host.time(); },
		random: () => Math.random(),
		between: (a, b) => a + Math.random() * (b - a),
		// noise is smooth, from -1 to 1, the same for the same place and seed.
		noise: (x, y, z = 0, seed = 0) => host.noise(num(x), num(y), num(z), seed | 0),

		get(p) { return host.get(...pos(p)); },
		// top is the height of the highest thing that isn't air or gas, -1 if
		// there is none.
		top(x, y) { return host.top(num(x), num(y)); },

		// Shapes. `where`: "all", "air" (only what is empty) or "stuff" (only
		// what isn't). They give how many voxels changed.
		ball(p, r, what, { where = "all", chance = 1 } = {}) { return host.ball(...pos(p), num(r), what, where, num(chance)); },
		box(a, b, what, { where = "all", chance = 1 } = {}) { return host.box(...pos(a), ...pos(b), what, where, num(chance)); },
		cone(p, r0, r1, h, what, { where = "all", chance = 1 } = {}) { return host.cone(...pos(p), num(r0), num(r1), num(h), what, where, num(chance)); },
		// change turns materials in a ball into others: {water: "ice"}.
		change(p, r, map, chance = 1) { return host.change(...pos(p), num(r), Object.keys(map), Object.values(map), num(chance)); },
		// blast breaks what is around p. throw: part that flies off; fill
		// and fillChance: what is left in the holes; gentle: only push; force:
		// how many times stronger than its reach calls for; boil: part of the
		// liquids that is gone instead of thrown.
		blast(p, power, { throw: t = 0.35, fill = "air", fillChance = 0, gentle = false, force = 1, boil = 0 } = {}) {
			host.blast(...pos(p), num(power), num(t), fill, num(fillChance), !!gentle, num(force), num(boil));
		},
		// fling sends one voxel flying; v is in voxels a second.
		fling(p, v, what) { return host.fling(...pos(p), ...pos(v), what); },
		// shower sends up to n voxels flying at once, from all over a disc of
		// radius r around p. Far cheaper than n flings.
		shower(p, r, n, what, v = { x: 0, y: 0, z: -40 }) { return host.shower(...pos(p), num(r), num(n), what, ...pos(v)); },
		// shoot sends something from one place to another. hit(p) is called
		// where it strikes, step(p) thirty times a second on the way.
		shoot({ from, to, speed = 60, drop = 0, size = 2, color = "#ffffff", glow = 0, model = "", fuse = 0, hit, step }) {
			const id = nextShot++;
			shots.set(id, { hit, step });
			host.shoot(id, ...pos(from), ...pos(to), num(speed), num(drop), num(size), color, num(glow), model, num(fuse), typeof step === "function");
		},
		// swallow draws what is loose or stands open within `reach` towards p, n
		// voxels a call at most, and ends what comes nearer than `core`.
		swallow(p, { core = 4, reach = 30, n = 300 } = {}) { return host.swallow(...pos(p), num(core), num(reach), num(n)); },
		push(p, r, speed) { host.push(...pos(p), num(r), num(speed)); },
		sound(name, p, volume = 1) { host.sound(String(name), ...pos(p), num(volume)); },
		flash(p, r, color = "#ffd080") { host.flash(...pos(p), num(r), color); },
		// shake makes the picture shake for whoever is nearer than r.
		shake(p, r) { host.shake(...pos(p), num(r)); },
		say(text) { host.say(String(text)); },

		after(seconds, fn) { need(typeof fn === "function", "after needs a function"); timers.push({ at: host.time() + num(seconds), every: 0, left: 1, fn }); },
		// repeat calls fn `times` times, `seconds` apart, the first at once.
		repeat(times, seconds, fn) {
			need(typeof fn === "function", "repeat needs a function");
			timers.push({ at: host.time(), every: num(seconds), left: num(times), n: 0, fn });
		},
		log(...a) { host.log(a.map(String).join(" ")); },
	};
	globalThis.game = game;
	globalThis.console = { log: game.log, warn: game.log, error: game.log };

	// ---- For Go ----

	globalThis.__engine = {
		rules() {
			const out = [];
			for (const [a, b, r] of reactions)
				for (const x of expand(a))
					for (const y of expand(b)) {
						const m = materials.find((m) => m.name === y);
						const q = typeof r === "function" ? r(m) : r;
						if (q) out.push({ from: x, with: y, a: x, b: y, ...q });
					}
			return JSON.stringify({
				materials, reactions: out, blast: blastShape,
				spells: spells.map(({ cast, ...s }) => s),
				things: things.map(({ build, ...t }) => t),
				towns, worlds, quest: theQuest,
			});
		},
		reset() { timers.length = 0; shots.clear(); },
		build(i, n) { things[i].build(game, n); },
		cast(i, tx, ty, tz, fx, fy, fz, first) {
			safely("spell " + spells[i].name, spells[i].cast, { to: { x: tx, y: ty, z: tz }, from: { x: fx, y: fy, z: fz }, first });
		},
		hit(id, x, y, z) {
			const s = shots.get(id);
			shots.delete(id);
			if (s && s.hit) safely("hit", s.hit, { x, y, z });
		},
		gone(id) { shots.delete(id); },
		fly(id, x, y, z) {
			const s = shots.get(id);
			if (s && s.step) safely("step", s.step, { x, y, z });
		},
		// tick runs what is due and gives how many timers are left.
		tick(now) {
			for (const t of [...timers]) {
				if (t.at > now) continue;
				safely("timer", t.fn, t.n);
				t.n++;
				if (--t.left > 0) t.at += t.every;
				else timers.splice(timers.indexOf(t), 1);
			}
			return timers.length;
		},
	};
})();
