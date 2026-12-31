// Package sfproto embeds the architecture and Kratos error option schemas.
package sfproto

import "embed"

//go:embed sf/arch/v2/arch.proto errors/errors.proto
var FS embed.FS
