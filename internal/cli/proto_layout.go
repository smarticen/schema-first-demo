package cli

import "path/filepath"

type protoLayout struct {
	api, conf, deps string
}

// Application sources and materialized workspaces share the same Buf roots.
// Generated Go packages live separately in api/ and internal/conf/.
var standardProto = protoLayout{"proto/api", "proto/conf", "proto/third_party"}

// A Buf descriptor set has no FileToGenerate field. Resolve roots from the
// application's API module, never by guessing from a filename prefix.
func apiInputs(root string) func(string) bool {
	dir := apiRoot(root)
	return func(path string) bool {
		return filepath.IsLocal(path) && fileExists(filepath.Join(dir, path))
	}
}

func apiRoot(root string) string {
	return filepath.Join(root, standardProto.api)
}

// Git omits empty directories, so a fresh model may consist of sf.yaml alone.
func isSchemaOnlyDir(root string) bool {
	if fileExists(filepath.Join(root, "go.mod")) || fileExists(filepath.Join(root, "buf.yaml")) {
		return false
	}
	return fileExists(filepath.Join(root, "sf.yaml")) || isProtoSource(root)
}
