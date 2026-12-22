// Package sfproto embeds the platform's canonical Protobuf schemas (meta/v1, common/v1)
// so the sf CLI can sync them cleanly into any consumer project.
package sfproto

import "embed"

//go:embed meta/v1/options.proto common/v1/types.proto
var FS embed.FS
