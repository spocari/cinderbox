// Command build holds the project's gobl tasks. From the project's folder:
//
//	go -C tools/build run .        lists them
//	go -C tools/build run . watch  builds, runs, and does so again on changes
package main

import (
	"log"
	"os"
	"path/filepath"
	"runtime"

	. "github.com/kettek/gobl"
)

func main() {
	root()
	exe := ""
	if runtime.GOOS == "windows" {
		exe = ".exe"
	}
	game := filepath.Join("bin", "cinderbox"+exe)
	serve := filepath.Join("bin", "serve"+exe)

	// The window build.
	Task("game").
		Exec("go", "build", "-trimpath", "-o", "bin/", "./cmd/cinderbox")
	// It reads rules/ from disk, so F5 in the game takes changes to them in.
	Task("play").
		Exec(game, "-rules", "rules")
	Task("run").
		Run("game").
		Run("play")
	// Scripts aren't watched here: F5 is quicker, and keeps the world.
	Task("watch").
		Watch("cmd/cinderbox/*.go", "internal/*/*.go", "internal/*/*.js", "assets/*").
		Run("game").
		Run("play")

	// The browser build: web/dist.
	Task("wasm").
		Env("GOOS=js", "GOARCH=wasm").
		Exec("go", "build", "-trimpath", "-ldflags=-s -w", "-o", "web/dist/cinderbox.wasm", "./cmd/cinderbox")
	Task("pack").
		Exec("go", "run", "./tools/pack")
	Task("server").
		Exec("go", "build", "-o", "bin/", "./tools/serve")
	Task("web").
		Run("wasm").
		Run("pack")
	Task("serve").
		Exec(serve)
	Task("runweb").
		Run("web").
		Run("server").
		Run("serve")
	Task("watchweb").
		Watch("cmd/cinderbox/*.go", "internal/*/*.go", "internal/*/*.js", "rules/*", "assets/*", "web/*.*").
		Run("web").
		Run("server").
		Run("serve")

	// Pictures and sounds are made by code: change cmd/mkassets, then run
	// this.
	Task("assets").
		Exec("go", "run", "./cmd/mkassets")

	Task("test").
		Exec("go", "vet", "./...").
		Exec("go", "test", "./...")
	Task("bench").
		Exec("go", "test", "-run", "xxx", "-bench", ".", "-benchtime", "0.5s", "./internal/...")

	if len(os.Args) < 2 {
		Go()
		return
	}
	if r := <-RunTask(os.Args[1]); r.Error != nil {
		os.Exit(1)
	}
}

// root goes to the project's folder, two up from this file's.
func root() {
	dir, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}
	for {
		b, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil && len(b) > 17 && string(b[:17]) == "module cinderbox\n" || len(b) > 18 && string(b[:18]) == "module cinderbox\r\n" {
			break
		}
		up := filepath.Dir(dir)
		if up == dir {
			log.Fatal("run this inside the project's folder")
		}
		dir = up
	}
	if err := os.Chdir(dir); err != nil {
		log.Fatal(err)
	}
}
