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
| Fly | F; Space up, Shift down |
| Cast | left button; hold it to pour |
| Pick a spell | wheel, 1 to 0, or click it |
| The other row, great spells and small | X |
| Turn and tilt the camera | drag with the right or middle button; or Q E and R V |
| Put the camera back | C |
| Zoom | - = |
| Cut the world open | [ ] or Page Down, Page Up |
| Numbers | F3 |
| Read the rules again | F5 (window, started with `-rules`) |
| Menu, full screen | Esc, F11 |
| Scroll the kept worlds in the menu | wheel, up and down arrows, or drag the scrollbar |

Destroying buildings gives points. They float up in gold where they were made;
the world's total is in the upper right corner.

## Change it

Materials, reactions, spells, trees, buildings and worlds are JavaScript in
[rules/](rules). Edit a file, press F5: same world, new rules.
[docs/SCRIPTING.md](docs/SCRIPTING.md) has every word they can use,
[docs/DESIGN.md](docs/DESIGN.md) how it all works, what was measured and what
is still open.
