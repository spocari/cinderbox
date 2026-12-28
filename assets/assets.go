// Package assets has the game's pictures and sounds, all made by
// cmd/mkassets.
package assets

import "embed"

//go:embed *.png *.it
var FS embed.FS
