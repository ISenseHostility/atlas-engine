//go:build embed

// Package web holds the built frontend. With the `embed` build tag the
// contents of dist/ (the Vite build output) are compiled into the binary, so
// one container serves both API and UI.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// FS returns the embedded frontend.
func FS() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil
	}
	return sub
}
