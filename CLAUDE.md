# CLAUDE.md

README.md has the commands, docs/DESIGN.md how it works and why,
docs/SCRIPTING.md what scripts can use. Keep all three true in the commit that
changes them.

- `go vet ./... && go test ./...` before each commit; `gofmt -l .` prints
  nothing; `GOOS=js GOARCH=wasm go build -o /dev/null ./cmd/cinderbox` builds.
- `internal/sim`: whole numbers, no clock, no global random numbers, no map
  iteration that changes the outcome, nothing that depends on which chunks
  are loaded beyond the neighbours. `TestSameSeedSameWorld` holds it to that.
- `internal/gen`: depends on seed, spec and place only. Round products
  (`float64(a*b)`) before adding. Generated land must lie still:
  `TestGeneratedLandIsStill`.
- Keep deltas, never chunks: on disk, in the browser, on a wire.
- `internal/view` reads a `game.Scene` and sends `game.Input`; it never writes
  to the world. `internal/game` doesn't draw.
- Drawing may come before the first Update after any change of scene.
- Numbers about materials, spells and worlds belong in `rules/`, not in Go.
- No script calls inside the automaton's step.
- `assets/` is made by `cmd/mkassets`; change that, not the files.
- gobl is GPL-3.0. Import it only in `tools/build`.
