# Scripting

`rules/*.js` run once at the start, by name, all in one place: what one file
defines, the next can use. They are plain JavaScript, run by
[ekuma](https://github.com/hajimehoshi/ekuma). A misspelt word or an unknown
material stops the game with a message that names it; on F5 the old rules stay.

`Math.random()` and `Date` follow the world's seed and time.

## material(name, {…})

| Word | For | |
|---|---|---|
| `kind` | all | `"solid"`, `"powder"`, `"liquid"` or `"gas"` |
| `colors` | all | `["#rrggbb", …]`, one picked for each voxel |
| `alpha`, `glow` | all | 0 to 1 |
| `hardness` | all | what a blast spends on one voxel; a fireball has 10 to spend |
| `tags` | all | names for `react("…", "#tag")` |
| `reach` | solid | voxels it sticks out unsupported; 255 never falls |
| `grip` | solid | how it holds together in a rigid piece, 0 (none) to 600; see below |
| `points` | solid | what one voxel of it is worth in a building (0), in steps of 0.01 |
| `breaks` | solid | what it becomes when it falls or is blown off |
| `density` | the rest | denser sinks; 1 to 255 |
| `fall` | powder, liquid | voxels a step (1) |
| `slide` | powder | chance to slide off a slope |
| `flow` | liquid | how far it looks for a way down, up to 12 |
| `wander` | liquid | steps it goes on over level ground, up to 63 |
| `move` | liquid, gas | chance to move at all in a step (1): thick or slow |
| `decay`, `into` | all | chance in a step to become `into` (`"air"`) |
| `or`, `orChance` | all | …or, with this chance, that instead |
| `emit`, `emitChance` | all | what it puts into empty neighbours, and how often |

Chances are for one voxel and one step; there are 30 steps a second. Something
with `decay` or `emit` never sleeps, so don't make a landscape of it.

A solid with a `grip` falls as a piece instead of crumbling. From 1 up it holds
others and stands for strength: the more, the thinner a trunk may be cut before
it tips. Below 1 it only comes along, and breaks off where it touches
something: leaves, glass. Without one it is ground, on which pieces stand.

`tinder` and `ash` are used by `20-reactions.js` only.

## react(a, b, {…})

When a voxel of `a` has `b` for a neighbour: with `chance`, `a` becomes the
reaction's `a`, `b` its `b`. `#tag` means every material with the tag, and a
function in place of the object gets the material `b` and gives the reaction.

`blast: 9` sets off a blast there. `slow: true` leaves it to random ticks.
`exposed: true` asks for air above `b`. Only `a` looks, so name what is rare or
restless first. Two materials have one reaction for each order.

`blasts({ throw, fill, fillChance })` is what such blasts do, as below.

## spell({…})

`name`, `hint`, `icon` (12 rows of 12 letters), `colors` (what the letters
mean), `every` (seconds between casts while held; 0: once a click), `row` (of
the bar; 0) and `cast({ to, from, first })`.

## thing(name, {…}) and world({…})

A thing's `build(g, n)` draws variant `n`, middle at 0, 0, lowest layer at
height 0. `variants`, `size` (at most 32 × 32), `sink` (layers under ground),
`soft` (fills only air: plants). What isn't joined to its lowest part is
taken off. What isn't `soft` counts as built: destroying it gives the `points` of
its materials.

A world has `name`, `hint`, `base` (height), `hills` (`scale`, `amount`,
`ridge`), `layers` from the top, `sea` (`height`, `material`, `shore`,
`beach`), `peaks` (`height`, `material`), `caves` (`wide`, `apart`, `material`
up to height `upTo`), `veins` (`material`, `scale`, `above`, `from`, `to`) and
`things` (`thing`, `every`, `chance`, `on`, `patch`, `in`), `towns` and `regions`.

`regions: { apart, blend, kinds }` gives a world stretches of different land, some
`apart` voxels from one to the next (64 or more); heights go over into each other
within `blend`, at most 0.18 of that. Each of `kinds`, up to 32, has a `name`, a
`share` (1) and its own `base`, `hills`, `layers`, `shore` and `peaks`, which the
world then must not have. `peaks` is a list here, upwards: `[{ height, material },
…]`. A thing or a town with `in: ["desert"]` is only in those regions; in a world
without any, a town's `in` means nothing.

`towns: { every, chance, skirt, kinds }`: the world is cut into squares `every`
voxels wide, each with one town at most; `skirt` is how far a town's level
ground takes to go over into the hills.

Land must lie still, or every chunk is kept as changed: use solids on slopes.
`go test ./internal/script` checks it.

Changing a world's numbers moves the land under worlds already kept. Give the
new one another name instead.

## town(name, {…})

A kind of town, for the `kinds` of a world's `towns`. See `50-towns.js`.

| Word | |
|---|---|
| `share` | how frequent it is beside the other kinds |
| `in` | names of the regions it is in; without it, all |
| `radius` | from the middle to the edge, in voxels |
| `ways` | roads through the middle: 1 or 2 |
| `gap` | most free voxels between two houses |
| `street`, `lanes` | `material`, `wide`, `wander` (how far it strays); lanes run beside the main streets, `apart` from each other |
| `square` | `half` its side, `material`, the `thing` in its middle |
| `stalls` | `thing`, `count`: on the square |
| `wall` | `material`, `high`, `thick`, `gate` (width), `tower` (a thing) |
| `houses` | things along the streets: `share`; `least`, which come first and stand most central; `most`; `from`, `to`: 0 the middle, 1 the edge |
| `along` | things beside the streets, one `every` so many voxels |
| `yards` | things on what is left: `count`, `from`, `to` |

A house's front, with its door, is its low y side; the town turns it to the
street. A player needs a door 4 wide and 9 high. The tallest thing settles how
high a town can lie: there are 64 voxels in all.

`holds: true` makes it a wizard's tower: destroying the thing in the middle of its
square gives the next great spell, in destruction mode.

A thing looks as it does because of what was drawn before it. Put new ones
last, or the land of worlds already kept changes.

## quest({…})

How spells are come by in destruction mode; `60-quest.js`. Without it there is only
free play. A spell it doesn't name is for free play alone, none may be in it twice.

| Word | |
|---|---|
| `start` | names of the spells known from the start |
| `points` | `[{ spell, at }, …]`: known once the world's points reach `at` |
| `towers` | `[{ spell, at }, …]`: each tower destroyed gives the next, sealed until the points reach `at`, which must not go down along the list. The last is victory |
| `flying` | the points from which players can fly (0) |
| `tower`, `town` | the part, 0 to 1, that has to go of a tower for its spell, and of a town until it counts as destroyed, which the wizard laughs at in free play too |

## game

| | |
|---|---|
| `ball(p, r, what, o)`, `box(a, b, what, o)`, `cone(p, r0, r1, h, what, o)` | draw; `o`: `where` (`"all"`, `"air"`, `"stuff"`), `chance`. Give the number of voxels changed |
| `change(p, r, { from: to }, chance)` | turn materials into others |
| `get(p)`, `top(x, y)` | the material there; the height of the ground |
| `blast(p, power, { throw, fill, fillChance, gentle, force, boil })` | power up to 72, over 28 it grows over some steps; `force`: times stronger than its reach calls for (1); `boil`: part of the liquids that is gone instead of thrown |
| `fling(p, v, what)` | one voxel, flying; `v` in voxels a second |
| `shower(p, r, n, what, v)` | up to `n` of them at once from a disc of radius `r`; 8000 can fly |
| `shoot({ from, to, speed, drop, size, color, glow, model, fuse, hit, step })` | models: `fireball`, `frost`, `bomb`, `meteor` |
| `swallow(p, { core, reach, n })` | for one step, draw what flies within `reach` towards `p`, up to `n` voxels that stand open too; what is within `core` is gone |
| `push(p, r, speed)`, `shake(p, r)` | throw players; shake the picture of those nearer than `r` |
| `sound(name, p, volume)`, `flash(p, r, color)`, `say(text)` | |
| `after(seconds, fn)`, `repeat(times, seconds, fn)` | |
| `time`, `random()`, `between(a, b)`, `noise(x, y, z, seed)`, `log(…)` | |

A call may run for a second. One that doesn't end stops all scripts; the world
goes on without them.
