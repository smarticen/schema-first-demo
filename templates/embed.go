// Package templates embeds the starter layout and application and module templates.
package templates

import "embed"

//go:embed all:layout all:apps all:modules all:languages
var FS embed.FS
