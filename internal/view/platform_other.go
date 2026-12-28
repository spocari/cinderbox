//go:build !js

package view

import (
	"os"
	"path/filepath"
	"slices"

	"cinderbox/internal/store"
)

var kept = map[string]string{}

func load(k string) string { return kept[k] }
func save(k, v string)     { kept[k] = v }

// DirShelf keeps worlds in a folder, each in one of its own.
type DirShelf string

func (d DirShelf) List() []string {
	all, err := os.ReadDir(string(d))
	if err != nil {
		return nil
	}
	type world struct {
		name string
		at   int64
	}
	var ws []world
	for _, e := range all {
		if s, err := os.Stat(filepath.Join(string(d), e.Name(), "world.json")); err == nil {
			ws = append(ws, world{e.Name(), s.ModTime().UnixNano()})
		}
	}
	slices.SortFunc(ws, func(a, b world) int { return int(max(-1, min(1, b.at-a.at))) })
	out := make([]string, len(ws))
	for i := range ws {
		out[i] = ws[i].name
	}
	return out
}

func (d DirShelf) Open(name string) store.Files {
	return store.Dir(filepath.Join(string(d), filepath.Base(name)))
}

// OnLeave is for browsers.
func (a *App) OnLeave() {}
