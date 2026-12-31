//go:build !embed_web

package main

import "io/fs"

// Without the web bundle the API only registers its own routes.
func webAssets() fs.FS { return nil }
