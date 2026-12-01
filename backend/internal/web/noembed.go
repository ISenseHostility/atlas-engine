//go:build !embed

// Package web holds the built frontend. Without the `embed` build tag
// nothing is compiled in; run the Vite dev server, or pass -static to the
// server.
package web

import "io/fs"

// FS returns nil: no frontend is embedded in this build.
func FS() fs.FS { return nil }
