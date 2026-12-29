// The last spell there is. In destruction mode having it is victory.

spell({
	name: "Black hole", hint: "Nothing gets away", row: 1, every: 0,
	colors: { k: "#08060c", o: "#ff8a1e", y: "#ffe08a", p: "#7a3cc8", d: "#3c1c6c" },
	icon: ["....dddd....", "..ddppppdd..", ".dppkkkkppd.", ".dpkkkkkkpd.", "dpkkkkkkkkpo", "dpkkkkkkkoyo", "dpkkkkkooyyo", "oyyyyyyyyoo.", ".oookkkkkpd.", ".dppkkkkppd.", "..ddppppdd..", "....dddd...."],
	cast({ to }) {
		const p = { ...to, z: Math.min(46, to.z + 16) }, grows = 250, lasts = 310;
		game.sound("quake", p, 1.5);
		game.flash(p, 60, "#b080ff");
		game.repeat(lasts, 1 / 30, (n) => {
			const r = n < grows ? Math.min(7, 1.5 + n / 14) : Math.max(1, 7 - (n - grows) / 9);
			// What falls in glows in a flat ring around it.
			game.cone({ ...p, z: p.z - 1 }, r * 2.1, r * 2.1, 1, "event horizon", { where: "air", chance: 0.3 });
			game.ball(p, r, "nothing");
			game.swallow(p, { core: r + 2, reach: Math.min(70, 14 + n * 0.4), n: n < grows ? 300 + n * 12 : 400 });
			if (n % 3 === 0) game.push(p, 60, -14);
			game.shake(p, 70);
			if (n % 40 === 0) game.sound("wave", p, 1.2);
			if (n % 60 === 30) game.sound("quake", p, 0.8);
		});
		game.after(lasts / 30 + 0.1, () => {
			game.ball(p, 9, "air");
			game.flash(p, 200, "#e0c8ff");
			game.sound("thunder", p, 1.5);
			game.blast(p, 72, { force: 2.8, throw: 0.03, fill: "smoke", fillChance: 0.05, boil: 0.3 });
		});
	},
});
