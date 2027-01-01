# Cinderbox

A voxel world that breaks, burns, floods and falls down, seen from an
isometric view. Every voxel is a cell of a cellular automaton. The world has
no edge: it is made from a seed, chunk by chunk, and only what changed in it
is kept. "Cinderbox" is a working title.

![Meadows](docs/meadows.png)
![Highlands](docs/highlands.png)

(Both drawn by a software renderer while testing, not taken from a real window.)

## Run it

Needs Go 1.27 or newer. The commands are the same in PowerShell and sh.

```sh
go mod tidy                       # once: writes go.sum
go -C tools/build mod tidy        # once
go -C tools/build run . run       # the game in a window
go -C tools/build run . runweb    # the game in a browser: http://localhost:8080
```

| Task | |
|---|---|
| `go -C tools/build run . watch` | build and run the window, again on every change to the Go code |
| `… watchweb` | the same for the browser build |
| `… game`, `… web` | build only: `bin/`, `web/dist/` |
| `… test`, `… bench` | all tests; all measurements |
| `… assets` | make pictures and sounds again after changing `cmd/mkassets` |

The tasks use [gobl](https://github.com/kettek/gobl). Without it:
`go run ./cmd/cinderbox -rules rules`.

Worlds are kept in `cinderbox/worlds` in the user's configuration folder
(`%AppData%` on Windows; `-worlds` names another) or in the browser's own
database.

## Controls

| | |
|---|---|
| Walk, jump | W A S D or arrows, Space |
| Fly, once you can | F; Space up, Shift down |
| Cast | left button; hold it to pour |
| Pick a spell | wheel, 1 to 0, or click it |
| The other row, great spells and small | X |
| Turn and tilt the camera | drag with the right or middle button; or Q E and R V |
| Put the camera back | C |
| Look through the wizard's eyes, and back | G (Esc also goes back); there the mouse, or Q E R V, turns the head, and spells go to the cross |
| Zoom | - = |
| Cut the world open | [ ] or Page Down, Page Up |
| Numbers | F3 |
| Read the rules again | F5 (window, started with `-rules`) |
| Menu, full screen | Esc, F11 |
| Scroll the kept worlds in the menu | wheel, up and down arrows, or drag the scrollbar |

The round shadow under the wizard, and in the air the yellow square around it, show
what you are over. The square brightens when something hides the place.

Destroying buildings gives points. They float up in gold where they were made;
the world's total is in the upper right corner. The wizard cackles when a town
is destroyed, and laughs like a maniac when a wizard's tower is.

The view through the wizard's eyes shows what you destroy at its true size.
Everything works there as in the usual view, but for the zoom, the tilt and the
cut; pick spells with the wheel, the digits and X.

## Two ways to play

The menu's `Mode` is for new worlds; a world keeps the one it was made with.

- **Destruction**: you begin with Fireball and Water. Points give further spells,
  and flying at 7000. The strongest are held in wizard's towers: each one you
  destroy gives the next, once you have the points it needs: 1250 for the first,
  about a village. The last is the Black hole, and having that is victory. The arrows under the points
  show the way to the nearest tower and town.
- **Free play**: every spell from the start.

`-world Meadows -mode free` starts one at once; without `-mode` it is destruction.

## Worlds

For a new world, choose its kind from the menu's drop-down list (a click, or up
and down arrows and Enter once it is open), then press `Start`.

- **Wildlands**: meadows, pine forests, mountains and deserts, wherever chance puts
  them. Lumber camps are in the forests, towns of clay and lost temples in the
  deserts.
- **Meadows** and **Highlands**: the same kind of land everywhere, with towns.
- **Proving ground**: flat, for trying things out.

## Change it

Materials, reactions, spells, trees, buildings and worlds are JavaScript in
[rules/](rules). Edit a file, press F5: same world, new rules.
[docs/SCRIPTING.md](docs/SCRIPTING.md) has every word they can use,
[docs/DESIGN.md](docs/DESIGN.md) how it all works, what was measured and what
is still open.
