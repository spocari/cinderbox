// Command cinderbox is the game: a window on a desktop, a page in a browser.
package main

import (
	"flag"
	"io/fs"
	"log"

	"github.com/hajimehoshi/ebiten/v2"

	"cinderbox/internal/view"
	"cinderbox/rules"
)

func main() {
	o := view.Options{Rules: fs.FS(rules.FS)}
	flag.StringVar(&o.World, "world", "", "start a new world of this kind at once")
	flag.StringVar(&o.Seed, "seed", "", "its seed: a number or any text without spaces")
	flag.IntVar(&o.Radius, "radius", 6, "chunks loaded around the player")
	platform(&o)
	flag.Parse()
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
