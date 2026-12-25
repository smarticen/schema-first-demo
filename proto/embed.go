// Package sfproto embeds the compile-time sf.v1 Protobuf extension options schema.
package sfproto

import "embed"

//go:embed sf/v1/options.proto kratos/errors/errors.proto
var FS embed.FS
