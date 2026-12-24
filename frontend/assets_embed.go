//go:build desktop

package frontend

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var rawDist embed.FS

// DistFS returns the built Svelte 5 static assets rooted at dist/.
func DistFS() (fs.FS, error) {
	return fs.Sub(rawDist, "dist")
}
