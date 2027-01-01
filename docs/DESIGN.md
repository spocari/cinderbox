# Design

## The world

- Voxels have whole-number places, z up. The world starts around 0, 0 and goes
  on in all four directions, negative and positive.
- A **chunk** is a column of 32 × 32 × 64 voxels, bedrock to sky, held whole
  while it is loaded. A **region** is a square of 16 × 16 chunks, and one file.
- `internal/gen` makes a chunk from the seed, the world's spec and the chunk's
  place, and from nothing else. It gives the same on every machine.
- What is kept is a **delta**: the voxels that differ from what the generator
  makes. It is worked out when a chunk is let go or saved. Something changed
  and changed back isn't in it. The generated chunk is never written anywhere.
- Chunks load around the players (6 chunks far), one each step, and leave
  again two chunks further out. Memory depends on the view, not on the world:
  about 0.35 MB a chunk, 40 to 50 MB in all.

| | |
|---|---|
| `internal/sim` | chunks, the automaton, blasts, debris, rigid pieces, deltas |
| `internal/gen` | land, regions and towns from a seed |
| `internal/store` | regions of deltas, as files |
| `internal/script` | rules, spells and things from JavaScript (ekuma) |
| `internal/game` | the authority: players, shots, streaming; and what to send others |
| `internal/view` | screen (ebistack, ui), sound (tracker), keys |

## Regions

`internal/gen/region.go`; the Wildlands have them (`rules/40-worlds.js`), and what
stands in them is in `rules/55-regions.js`.

- A region has its own height, hills, layers, shore and peaks. Sea, caves and veins
  are the world's.
- The world is cut into squares with one point in each, of a region by chance. A
  column belongs to the nearest point, seen through noise so that borders wind.
- Near a border the heights of both sides are mixed, by how much further the other
  point is. The ground is of one side only, with a ragged edge.
- Only the nine points around are looked at, so heights can be mixed over at most
  0.18 of the distance between points. `TestRegionsHaveNoSeams` checks it.
- Things and towns can be kept to some regions. A town's kind is picked among those
  of the region in the middle of its square, and its own middle has to be in one.
- A world without regions is made exactly as before there were any.

## Towns

`internal/gen/town.go`; what they look like is in `rules/50-towns.js`.

- The world is cut into large squares with one town at most in each, slopes
  around it included. A column has one town to ask about, towns never meet.
- A place is tried up to eight times in a square: not in a lake, not on a
  cliff, not where players begin. About three squares in four get a town
  in Meadows, more in Highlands.
- Its ground is level, and goes over into the land in the skirt. `Top` knows
  that, so all else (things, caves, veins) follows.
- A plan of it is drawn once and remembered: streets, square, then houses along
  them, front to the street, those with `least` first and most central; then
  lamps, stalls, fields and trees on what is left. A chunk takes from the plan
  what falls into it, so it depends on seed, spec and place as ever.
- What is wild keeps out of towns and off their roads.

## The automaton

Thirty steps a second. A voxel is four bytes: material, a byte its kind uses,
the step it last moved in, a tint.

- **Powder** falls, then slides off slopes. **Liquid** falls, then looks a few
  voxels each way for a way down; pressed from above it spreads; otherwise it
  wanders a little and rests. **Gas** rises and wanders; fire is one.
- **Solids** hold each other up. Resting on something passes support on whole,
  clinging costs some for each voxel, so each material has a reach. What is
  cut off runs out of support within a second and crumbles to rubble.
  What has a `grip` falls as one piece instead (below).
- **Reactions**: a voxel with a certain neighbour turns both into something
  else, by chance. **Slow reactions** wait for random ticks, so that grass can
  grow in a world that sleeps.
- **Blasts** spread voxel by voxel, each costing its hardness, so rock
  shields. Part of what breaks flies off as debris and lands as voxels.
  Liquids are never lost to a blast unless it says so (`boil`). Above power 28
  a front runs outwards over several steps, at most some 24,000 voxels in each.
- Sections of 16³ voxels sleep once nothing in them changes. A step costs what
  moves, not what is loaded.
- Only chunks with all eight neighbours are stepped. The rim waits, and
  carries on when its neighbours come.
- Whole numbers only. Each chunk draws its random numbers from the seed, the
  tick and its place, so results depend neither on loading order nor on
  machine. (Players and shots use fractions: one side decides on those.)

Known limit: water doesn't rise in a second pipe to the level of the first.

## Rigid pieces

Towers topple and trees fall: `internal/sim/rigid.go`.

- **Which.** Materials with a `grip` make pieces, all other solids are ground.
  A voxel that loses what was under it has its piece looked at: what is joined
  to it at its height or above, against what is left to stand on. It falls when
  its weight tips it over the edge of that harder than the grip of the rest
  holds it back. A piece that runs out of support is taken, too, if nothing
  joins it to the ground. Two looks a chunk and step at most, and
  none for 12 steps after one that found a hill.
- **Limits.** 30 to 6000 voxels, within the chunk and its neighbours; more is a
  hill and crumbles as before. 64 bodies, then the rest crumbles.
- **Falling.** The piece leaves the automaton as a `Body`: voxels in a lattice,
  a middle, a turn. In whole numbers, so the same on every machine. Leaves and
  glass break off where they strike.
- **Breaking.** A hard blow across a piece snaps it where it bends most for the
  grip there, up to four times over. Bits become debris.
- **Rest.** A piece that has gone over and gets no lower is braked hard, one that
  is upright only after 90 steps: until then it may rock and still go over. Once
  it has hardly moved for 12 steps, 6 if it is down, it is lowered onto what it
  lies on and written back as voxels, turned; the count changes by a few in a
  hundred. For a second after that nothing there is looked at for balance: what
  came to rest leaning stands. Towers take some three to four seconds in all. Nothing but voxels is ever
  kept: `World.Landed` shows a world being saved as if all had come down.
- Bodies wait at the rim like everything, and are put down when a chunk they
  are in goes.

Known limits: bodies pass through each other and through players until they
rest. Blasts, fire and water don't act on them on their way. They are shown and
sent as if each outer voxel were debris, which is simple but not small.

## Points

`internal/game/score.go`; what a voxel is worth is each material's `points`.

- Destroying what people built gives points: whatever a thing that isn't `soft`
  or a town's wall is made of. Land, trees, streets and what players put up give
  none. `gen.World.Built` says which voxels of a chunk those are; it is asked
  when something in the chunk first changes.
- A voxel counts once, when it first is something else than the generator made
  it, whatever did that: a blast, fire, acid, a fall. Put back and destroyed
  again it gives nothing, unless its chunk was let go in between.
- What goes within 20 voxels of a place is counted together and paid as one
  event, once it is quiet there or after 40 steps: the number that floats up.
  Fractions wait for more.
- One total for a world and all its players, kept in `world.json` and sent to
  mirrors. Who destroyed something isn't known: fires and falls have no owner.

## Destruction mode

`internal/game/quest.go`; what each spell asks for is in `rules/60-quest.js`.

- A world has a mode, kept in `world.json`; one without is of free play. Both have
  the same land, wizard's towers included.
- A wizard's tower is a kind of town that `holds` something, so it has its own
  square of the world and level ground. About one square in five is one.
- For each town the voxels destroyed are counted, once each like points, and kept,
  in free play as well: the wizard gloats over a town (`cackle`) or a tower
  (`laugh`) in both modes, once each. All players hear it, however far away.
  What counts stands above its ground: of a tower only the tower itself.
- Which spells are known isn't kept: it follows from the points and the number of
  towers destroyed. So new numbers in the rules hold for kept worlds at once.
- Towers give spells in a fixed order, whichever is destroyed first, so none is
  wasted and the last is always the Black hole.
- A tower's spell asks for points as well, so that towns can't be passed over: the
  first for about a small village's. A tower can be destroyed before; its spell
  waits.
- `Game` refuses to cast what isn't known, and to fly below the points for that. Mirrors are sent the towns' counts and
  work out the rest.
- `gen.World.Nearest` finds places of towns without drawing their plans.
- The black hole is `World.Swallow`, called each step by the spell's script: lines
  outwards in directions by chance, each taking the first voxel it meets.

## Multiplayer

Not there yet, but nothing stands in its way:

- `game.Game` is the only authority. It takes one small `Input` for each player
  and step, handles any number of players anywhere in the world, and draws
  nothing.
- The screen reads a `game.Scene`. `game.Mirror` is one, kept up from bytes.
- `game.Follower` makes those bytes for each player: for a chunk that comes
  into view its delta, afterwards only the voxels that change. The land itself
  is never sent; both sides make it from the seed. Both must have the same
  rules, which is checked.
- A test runs two players hundreds of voxels apart, each followed by bytes
  alone, and compares every voxel.

Missing: sending a rigid piece once and then only where it is, a connection, a server program, prediction of one's own steps,
trusting nobody's input more than now.

## Drawing

The land is one sprite stack drawn by ebistack: each layer of the world is a
slice. Sections of 8 layers get a slot in a 2048 × 2048 texture, two slices for
each layer (sides, tops), painted again when voxels in them change; there are as
many textures as the view needs. Painting has 4 ms a frame: land never painted
comes first, then what has waited longest. A
section is an `ebistack.Sheet` whose frames are its layers; going through the
world layer by layer lets players, shots and debris go in between. No terrain
renderer of its own was needed.

The camera turns all the way round and tilts from 20 to 80 degrees above level.
Below some 27 degrees walls are taller than two slices fill, so the sides' slice
is drawn twice: half as many draws again.

Players are drawn among the layers, so what stands before them covers them. The
covered part shows as an outline: for each few pixels of it, a line towards the
camera is followed through the voxels (0.4 ms a player).

A round shadow straight below each player, on whatever voxel tops are there, shows
what they are over. While they are in the air a yellow square marks the place too,
over everything, brighter if something stands before it.

Debris and falling pieces are single voxels to the view. Each frame a hash table
of their places tells which sides of each are covered and what shades it, so they
have the light, the shadows and the glow they had as land
(`internal/view/aloft.go`). They cast shadows on each other, not on the land.

What can't be seen isn't drawn: buried voxels, layers below the lowest ground
in a chunk, chunks off screen. Shadows come from a low sun and the height of
the ground. A cut height hides the layers above it.

### Through the player's eyes

`internal/view/eye.go`, `eyedraw.go` and the two `.kage` shaders. A sprite stack has no
perspective, so this view is drawn another way. The voxels of 15 × 15 chunks go
to a 2048 × 2048 texture, one byte each: a number in a palette of materials'
colours. For each pixel a shader follows a ray from voxel to voxel; a small
texture that says which blocks of 8 × 8 × 8 hold anything lets it leap over air.
A chunk's place in the texture is its coordinates modulo 16, so walking on
replaces only what came into range. What changes is sent again, 8 layers of a
chunk at a time, for 4 ms an update, the nearest first.

The view ends in haze after 192 voxels, as far as chunks are loaded. From what a
ray meets, a second one goes to the sun, which stands where it does in the usual
view. The 16 lights that matter most, of fires, shots and blasts, shine on the
land around them, through walls.

The land's picture keeps in its alpha how far away each pixel is. By that a second
shader draws what moves over it: debris, falling pieces, shots and other players
are cubes, each a rectangle in which a ray is tried against the cube, drawn from
the farthest to the nearest. Glows are added the same way. Cubes cast no shadows,
and show undimmed through water and smoke.

Spells go to the voxel in the middle, found by the same walk through the voxels
that finds what hides a player; without one, to a place 80 voxels ahead.

## Scripts

ekuma reads the rules once; materials and reactions become tables for the
automaton. Asking a script about every voxel would take seconds a step (1.7 µs
a call, 12 µs in WebAssembly), so scripts run only when something is cast, when
it strikes, and on timers. Trees and buildings are drawn by scripts at the
start and copied by the generator.

## Measured

On one core of a 2.3 GHz Xeon in a cloud machine; WebAssembly in Node 22 on
the same. `go -C tools/build run . bench` measures again.

| | Native | WebAssembly |
|---|---|---|
| Step, 5 × 5 chunks: a lake, a dune and a burning wood let loose at once | 2.8 ms | 8 ms |
| Step, 5 × 5 chunks, every voxel awake | 7.9 ms | 32 ms |
| Blast of power 12 | 0.08 ms | 0.23 ms |
| Make a chunk of land | 0.7 to 1 ms | 1.7 to 2.2 ms |
| Paint a layer of a chunk (32 × 32) | 6.5 µs | 26 µs |
| Update with rain, everything but drawing | 2.8 ms | 4.9 ms |
| Great spells, mean of 12 s | 0.6 to 3.3 ms | 3 to 10 ms |
| Great spells, worst step | 8 ms | 20 to 40 ms |
| Read the rules | 8 ms | 100 ms |

A step has 33 ms. A frame at 1280 × 720 (drawn at 640 × 360) takes 1500 to
2500 slices and fills 10 to 20 million pixels; zoomed out, 4000. 60,000 changed
voxels were kept in 16 kB before compression; a hole from a fireball in about
230 bytes. One player was sent about 1 kB a step while casting fireballs and
flying, 15 kB for a whole landscape falling down.

Rigid pieces, measured later on a 3.1 GHz Core i9: a step of a small world with
a tower of 1400 voxels falling takes 0.06 ms, 0.15 ms in WebAssembly. Great
spells take 0.1 to 0.3 ms a step more than before there were any. A falling
tower costs a player some 6 kB a step.

Towns, on the same Core i9: a chunk of land takes as long as without them. The
plan of a city takes 2 ms, once, 5 ms in WebAssembly, 10 ms at worst. Reading
the rules takes 50 ms with all the houses, 240 ms in WebAssembly. Five seconds
of fireballs in a city: 0.8 ms a step, 11 ms at worst.

A chunk of the Wildlands takes 1.7 ms on it, as long as one of the Highlands; of
Meadows 1.1 ms.

Counting points on it takes 3 µs a step while a nuke goes off in a city, 1 ms at
worst. A fireball at a house gives about 10 points, a nuke 900 in a small
village and 2300 in a city, and the black hole somewhat more in a city. That one
takes 6 ms a step in a city, 18 ms at worst. A wizard's tower takes some twenty
seconds of fireballs.

The view through the player's eyes, on an RTX 2070 at 1280 × 720 (drawn at
640 × 360), in a city: 0.65 ms a frame, 2.4 ms with 3000 voxels in flight from a
nuke, nearly all of it on the processor. Sending all the land at first takes 35 to
50 ms, spread over some updates; while a nuke goes off, 3 ms an update, 7 ms if
all that changed at worst is sent at once. In Edge a frame takes 2 to 3.5 ms, 6 ms
in a nuke. That falls to 12 frames a second for a second there, and to 8 to 15 for
several seconds in the usual view. No weaker graphics card was tried.

**Not measured or tried: playing in a real browser, sound by ear, frame times of
the usual view on a real graphics card.** The drawing was first written against a software stand-in for
Ebitengine; since then a city was looked at in a real window on Windows.

## Chosen without asking: change any of it

- Name, wizard, art, sounds, music.
- Chunk 32 × 32 × 64, region 16 × 16, 6 chunks of view. The first two make kept
  worlds unreadable when changed (`internal/sim/world.go`); the last is
  `-radius`.
- Fifty-four materials, their numbers and reactions (`rules/`).
- Fourteen spells: fireball, water, dig, bomb, frost, lava, acid, sand, oil,
  TNT, wall, vine, rain, meteors. Fourteen great ones: nuke, airstrike, cluster
  bomb, asteroid, volcano, earthquake, firestorm, lake, tidal wave, storm,
  blizzard, lava flood, acid rain, dune. And the black hole.
- What gives which spell, and when; flying at 7000 points.
- Four worlds: Wildlands, Meadows, Highlands, Proving ground. All but the last have
  towns.
- Four regions of the Wildlands: meadows, pine forest, mountains, desert; about as
  much of each, some 600 voxels from one to the next.
- Seven towns: outpost, small village, bustling village, city, and in the Wildlands
  lumber camp, desert town and lost temple. Nobody lives there.
  Nor in the wizard's towers.
- What destroying buildings is worth.
- Nobody gets hurt. Blasts only throw the player.
- Player: 26 voxels a second, jumps 6 high, steps up 3.
- The picture is drawn at half size on a 720-line window, for the pixel look.

## Next, if wanted

1. A server and a connection for `Follower` and `Mirror`.
2. Rigid pieces drawn as sprites and sent as such; players hit and carried by
   them.
3. Danger: health, enemies that burn and drown, things to protect.
4. Stepping chunks on several cores (window and server only).
5. Touch controls.
