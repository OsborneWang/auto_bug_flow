// Package web embeds the built Vue frontend assets.
package web

import (
	"embed"
	"io/fs"
)

// distFS contains web/dist produced by `pnpm build`.
//
//go:embed all:dist
var distFS embed.FS

// Dist returns the embedded frontend filesystem rooted at dist.
func Dist() fs.FS {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		return distFS
	}
	return sub
}
