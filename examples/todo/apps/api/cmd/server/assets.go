//go:build embed_web

package main

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var site embed.FS

func webAssets() fs.FS {
	files, err := fs.Sub(site, "dist")
	if err != nil {
		panic(err)
	}
	return files
}
