//go:build !js

package main

import (
	"flag"
	"log"
	"os"
	"path/filepath"

	"cinderbox/internal/view"
)

var folder, scripts string

func platform(o *view.Options) {
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	flag.StringVar(&folder, "worlds", filepath.Join(d, "cinderbox", "worlds"), "folder worlds are kept in")
	flag.StringVar(&scripts, "rules", "", "folder with the rules' scripts, read again on F5; without it the ones built in")
}

func settle(o *view.Options) {
	o.Shelf = view.DirShelf(folder)
	if scripts != "" {
		if s, err := os.Stat(scripts); err != nil || !s.IsDir() {
			log.Fatalf("-rules: %s isn't a folder", scripts)
		}
		o.Rules = os.DirFS(scripts)
	}
}
