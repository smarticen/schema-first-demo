// Package templates embeds the default kratos-layout v3 project template
// and the overridable codegen templates (templates/codegen/*.tmpl).
package templates

import "embed"

//go:embed all:kratos-layout all:codegen
var FS embed.FS
