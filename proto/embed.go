// Package sfproto embeds the compile-time sf.v1 and sf.arch.v2 Protobuf extension options schemas.
package sfproto

import "embed"

//go:embed sf/v1/options.proto sf/arch/v2/arch.proto errors/errors.proto
var FS embed.FS
