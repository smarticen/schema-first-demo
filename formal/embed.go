// Package formal supplies the same pinned Lean sources to sf prove and CI.
// Generated applications do not depend on this package or on Lean.
package formal

import "embed"

//go:embed lean/lean-toolchain lean/lakefile.lean lean/lake-manifest.json lean/SfCore.lean lean/SfCore/*.lean
var FS embed.FS
