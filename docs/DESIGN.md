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
| `internal/sim` | chunks, the automaton, blasts, debris, deltas |
| `internal/gen` | land from a seed |
| `internal/store` | regions of deltas, as files |
| `internal/script` | rules, spells and things from JavaScript (ekuma) |
| `internal/game` | the authority: players, shots, streaming; and what to send others |
| `internal/view` | screen (ebistack, ui), sound (tracker), keys |

## The automaton

Thirty steps a second. A voxel is four bytes: material, a byte its kind uses,
the step it last moved in, a tint.

- **Powder** falls, then slides off slopes. **Liquid** falls, then looks a few
  voxels each way for a way down; pressed from above it spreads; otherwise it
  wanders a little and rests. **Gas** rises and wanders; fire is one.
- **Solids** hold each other up. Resting on something passes support on whole,
  clinging costs some for each voxel, so each material has a reach. What is
  cut off runs out of support within a second and crumbles to rubble.
  It falls voxel by voxel, not as a rigid piece.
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

Missing: a connection, a server program, prediction of one's own steps,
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

What can't be seen isn't drawn: buried voxels, layers below the lowest ground
in a chunk, chunks off screen. Shadows come from a low sun and the height of
the ground. A cut height hides the layers above it.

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

**Not measured or tried: real Ebitengine, a real window, a real browser, a
graphics card, sound by ear.** The libraries' downloads were refused where this
was written, so it ran against a software stand-in for Ebitengine.

## Chosen without asking: change any of it

- Name, wizard, art, sounds, music.
- Chunk 32 × 32 × 64, region 16 × 16, 6 chunks of view. The first two make kept
  worlds unreadable when changed (`internal/sim/world.go`); the last is
  `-radius`.
- Thirty-three materials, their numbers and reactions (`rules/`).
- Fourteen spells: fireball, water, dig, bomb, frost, lava, acid, sand, oil,
  TNT, wall, vine, rain, meteors. Fourteen great ones: nuke, airstrike, cluster
  bomb, asteroid, volcano, earthquake, firestorm, lake, tidal wave, storm,
  blizzard, lava flood, acid rain, dune.
- Three worlds: Meadows, Highlands, Proving ground.
- Nobody gets hurt. Blasts only throw the player.
- Player: 26 voxels a second, jumps 6 high, steps up 3.
- The picture is drawn at half size on a 720-line window, for the pixel look.

## Next, if wanted

1. A server and a connection for `Follower` and `Mirror`.
2. Rigid pieces: a tower that topples instead of crumbling.
3. A goal: health, enemies that burn and drown, things to protect.
4. Stepping chunks on several cores (window and server only).
5. Touch controls.
