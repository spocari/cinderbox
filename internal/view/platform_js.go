//go:build js

package view

import (
	"strings"
	"syscall/js"

	"cinderbox/internal/store"
)

// What the program asks of the page it runs in. web/index.html has the other
// half: it reads all kept files into memory before it starts the program, and
// writes them through to the browser's own database.

func load(k string) (v string) {
	defer func() { _ = recover() }() // private windows may refuse even to look
	if x := js.Global().Get("localStorage").Call("getItem", "cinderbox-"+k); x.Type() == js.TypeString {
		v = x.String()
	}
	return v
}

func save(k, v string) {
	defer func() { _ = recover() }()
	js.Global().Get("localStorage").Call("setItem", "cinderbox-"+k, v)
}

// PageShelf keeps worlds in the browser.
type PageShelf struct{}

func page() js.Value { return js.Global().Get("cinderboxFiles") }

func (PageShelf) List() []string {
	l := page().Call("list")
	out := make([]string, l.Length())
	for i := range out {
		out[i] = l.Index(i).String()
	}
	return out
}

func (PageShelf) Open(name string) store.Files { return pageFiles(strings.ReplaceAll(name, "/", "_")) }

type pageFiles string

func (f pageFiles) Read(name string) ([]byte, error) {
	v := page().Call("read", string(f), name)
	if v.Type() != js.TypeObject {
		return nil, nil
	}
	b := make([]byte, v.Length())
	js.CopyBytesToGo(b, v)
	return b, nil
}

func (f pageFiles) Write(name string, b []byte) error {
	a := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(a, b)
	page().Call("write", string(f), name, a)
	return nil
}

// OnLeave has the page save when it is closed or put away.
func (a *App) OnLeave() {
	js.Global().Set("cinderboxSave", js.FuncOf(func(js.Value, []js.Value) any { a.Close(); return nil }))
}
