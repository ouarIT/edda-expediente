//go:build !desktop

package frontend

import (
	"io/fs"
	"testing/fstest"
)

// DistFS returns a minimal placeholder FS when built without -tags desktop
// (so go test ./... and headless CLI builds do not require frontend/dist).
func DistFS() (fs.FS, error) {
	return fstest.MapFS{
		"index.html": {
			Data: []byte(`<!doctype html><html lang="es-MX"><head><meta charset="utf-8"><title>Edda</title></head><body><p>Compila con -tags desktop tras ejecutar bun run build en frontend/.</p></body></html>`),
		},
	}, nil
}
