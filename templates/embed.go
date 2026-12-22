// Package templates embeds all composable layout presets, modules, deployment templates, and domain snippets.
package templates

import "embed"

//go:embed all:presets all:modules all:deploy all:snippets
var FS embed.FS
