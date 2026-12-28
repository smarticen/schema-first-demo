package cli

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The source roots are independent of Go package names and output paths.
// Buf strips the module root, so imports (todo/v1/..., conf/conf.proto,
// sf/arch/v2/...) are identical for both layouts.
type protoLayout struct {
	api, conf, deps string
}

var (
	standardProto = protoLayout{"proto/api", "proto/conf", "proto/third_party"}
	legacyApp     = protoLayout{"api", "internal/conf", "third_party"}
	legacySchema  = protoLayout{"schema/api", "schema/conf", "third_party"}
)

func protoPaths(root string) protoLayout {
	switch {
	// A plugin-only build has generated Go packages in api/ and its
	// configuration contract in proto/conf/. No API copies are required.
	case dirExists(filepath.Join(root, standardProto.api)), fileExists(filepath.Join(root, standardProto.conf, "conf.proto")):
		return standardProto
	case dirExists(filepath.Join(root, legacyApp.api)):
		return legacyApp
	case dirExists(filepath.Join(root, legacySchema.api)):
		return legacySchema
	case dirExists(filepath.Join(root, legacyApp.deps)):
		return legacyApp
	default:
		return standardProto
	}
}

// A Buf descriptor set has no FileToGenerate field. Resolve roots from the
// application's API module, never by guessing from a filename prefix.
func apiInputs(root string) func(string) bool {
	dir := apiRoot(root)
	return func(path string) bool {
		return filepath.IsLocal(path) && fileExists(filepath.Join(dir, path))
	}
}

func apiRoot(root string) string {
	return filepath.Join(root, protoPaths(root).api)
}

// A fresh model may consist of sf.yaml alone after a Git checkout because
// Git omits empty proto directories. Keep legacy schema trees without sf.yaml.
func isSchemaOnlyDir(root string) bool {
	if isProtoSource(root) {
		return true
	}
	if fileExists(filepath.Join(root, "go.mod")) || dirExists(filepath.Join(root, "api")) {
		return false
	}
	if fileExists(filepath.Join(root, "sf.yaml")) && !fileExists(filepath.Join(root, "buf.yaml")) {
		return true
	}
	if dirExists(filepath.Join(root, "proto/api")) || hasCRUDModels(root) {
		return false
	}
	return dirExists(filepath.Join(root, "schema"))
}

// Never silently drop part of a contract if a migration is incomplete.
// Generated Go files in api/ and internal/conf/ are expected.
func checkProtoLayout(root string) error {
	layout := protoPaths(root)
	var others []string
	switch layout {
	case legacySchema:
		others = []string{legacyApp.conf, standardProto.conf, standardProto.deps}
	case legacyApp:
		others = []string{legacySchema.api, legacySchema.conf, standardProto.conf, standardProto.deps}
	default:
		others = []string{legacyApp.api, legacyApp.conf, legacySchema.api, legacySchema.conf, legacyApp.deps}
	}
	for _, src := range others {
		dir := filepath.Join(root, src)
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".proto") {
				return fmt.Errorf("mixed protobuf layouts: %s conflicts with %s, finish moving contracts before generating", path, layout.api)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// A legacy project may be missing an optional stock Buf plan. Only translate
// the embedded defaults. Never rewrite a user's custom plugin configuration.
func stockBufPlan(root string, raw []byte) []byte {
	if protoPaths(root) == standardProto {
		return raw
	}
	r := strings.NewReplacer(
		"proto/api", legacyApp.api, "proto/conf", legacyApp.conf, "proto/third_party", legacyApp.deps,
		"path: proto\n    excludes: [proto/api, proto/third_party, proto/model]", "path: internal",
	)
	return []byte(r.Replace(string(raw)))
}
