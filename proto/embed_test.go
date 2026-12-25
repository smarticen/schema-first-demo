package sfproto

import (
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func TestProtoSourceTreeHasNoGeneratedGo(t *testing.T) {
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && strings.HasSuffix(path, ".pb.go") {
			t.Errorf("generated Go file must not live in the Protobuf source tree: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
