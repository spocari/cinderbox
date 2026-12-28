// Command serve shows the browser build on this machine:
//
//	go run ./tools/serve
//
// Any web server can do it instead: web/dist is plain files.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "where to listen; :8080 lets the network in")
	dir := flag.String("dir", filepath.Join("web", "dist"), "folder to show")
	flag.Parse()
	if _, err := os.Stat(filepath.Join(*dir, "index.html")); err != nil {
		log.Fatalf("%s has no page yet: build it first (go -C tools/build run . web)", *dir)
	}
	files := http.FileServer(http.Dir(*dir))
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		if r.URL.Path == "/cinderbox.wasm" {
			full := filepath.Join(*dir, "cinderbox.wasm")
			if s, err := os.Stat(full); err == nil {
				w.Header().Set("X-Size", fmt.Sprint(s.Size()))
			}
			if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
				if _, err := os.Stat(full + ".gz"); err == nil {
					w.Header().Set("Content-Type", "application/wasm")
					w.Header().Set("Content-Encoding", "gzip")
					http.ServeFile(w, r, full+".gz")
					return
				}
			}
		}
		files.ServeHTTP(w, r)
	})
	log.Printf("http://%s", strings.Replace(*addr, "0.0.0.0", "localhost", 1))
	log.Fatal(http.ListenAndServe(*addr, h))
}
