// Package tsprobe embeds the Node scripts that inspect a generated application.
package tsprobe

import _ "embed"

//go:embed probe.mjs
var Probe string

//go:embed cache.mjs
var Cache string

//go:embed declarations.mjs
var Declarations string
