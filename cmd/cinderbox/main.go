// Command cinderbox is the game: a window on a desktop, a page in a browser.
package main

import (
	"flag"
	"io/fs"
	"log"

	"github.com/hajimehoshi/ebiten/v2"

	"cinderbox/internal/game"
	"cinderbox/internal/view"
	"cinderbox/rules"
)

func main() {
	o := view.Options{Rules: fs.FS(rules.FS)}
	flag.StringVar(&o.World, "world", "", "start a new world of this kind at once")
	flag.StringVar(&o.Seed, "seed", "", "its seed: a number or a word")
	mode := flag.String("mode", game.Destruction, "of new worlds: destruction, where spells are earned, or free")
	flag.IntVar(&o.Radius, "radius", 6, "chunks loaded around the player")
	platform(&o)
	flag.Parse()
	switch *mode {
	case "free":
		o.Mode = game.Free
	case game.Destruction:
		o.Mode = game.Destruction
	default:
		log.Fatalf("-mode: %q is neither destruction nor free", *mode)
	}
	settle(&o)
	a, err := view.New(o)
	if err != nil {
		log.Fatal(err)
	}
	a.OnLeave()
	ebiten.SetWindowSize(1280, 720)
	ebiten.SetWindowTitle("Cinderbox")
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowClosingHandled(true)
	if err := ebiten.RunGame(a); err != nil {
		log.Fatal(err)
	}
}
