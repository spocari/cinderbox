// Package rules has the game's own rules, for programs that carry them.
package rules

import "embed"

//go:embed *.js
var FS embed.FS
