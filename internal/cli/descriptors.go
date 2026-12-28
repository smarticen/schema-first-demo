package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

const apiDescriptorFile = ".sf/api.binpb"

func buildAPIDescriptors(root string, env []string) (*descriptorpb.FileDescriptorSet, error) {
	path := filepath.Join(root, apiDescriptorFile)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	return compileDescriptors(root, env, path)
}

func compileDescriptors(root string, env []string, path string) (*descriptorpb.FileDescriptorSet, error) {
	s, err := compileSnapshot(root, env, path)
	return s.set, err
}

// Preserve the original file next to its decoded value. Do not ask the
// reader whose result is being checked to regenerate its own input.
type descriptorSnapshot struct {
	set   *descriptorpb.FileDescriptorSet
	bytes []byte
}

func compileSnapshot(root string, env []string, path string) (descriptorSnapshot, error) {
	if err := runCmd(root, env, "buf", "build", protoPaths(root).api, "--as-file-descriptor-set", "-o", path); err != nil {
		return descriptorSnapshot{}, err
	}
	return readSnapshot(path)
}

func readSnapshot(path string) (descriptorSnapshot, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return descriptorSnapshot{}, err
	}
	s := descriptorSnapshot{set: new(descriptorpb.FileDescriptorSet), bytes: raw}
	if err = proto.Unmarshal(raw, s.set); err != nil {
		return descriptorSnapshot{}, fmt.Errorf("unmarshal %s: %w", path, err)
	}
	return s, nil
}

// prepareAPIWorkspace installs the API-only Buf workspace. Both Node projects
// and standalone model checks use it without generating a Go application.
func prepareAPIWorkspace(root, module string) error {
	for dest, src := range map[string]string{"buf.yaml": "typescript/buf.yaml", "buf.lock": "kratos-layout/buf.lock"} {
		if err := copyEmbeddedOnce(src, filepath.Join(root, dest)); err != nil {
			return err
		}
	}
	return SyncCompileTimeProtos(root, module)
}

// The lint, inference, and generation paths compile the same Buf workspace.
func prepareModelWorkspace(root string, cfg *ProjectConfig, env []string) error {
	if cfg.Target == targetTypeScript {
		if err := prepareAPIWorkspace(root, "generated.local"); err != nil {
			return err
		}
	} else if fileExists(filepath.Join(root, "buf.yaml")) {
		if err := SyncCompileTimeProtos(root, cfg.GoModule); err != nil {
			return err
		}
	}
	if fileExists(filepath.Join(root, "buf.yaml")) {
		if _, err := EnsureBufProtovalidateDep(root); err != nil {
			return err
		}
	}
	if bufLockNeedsUpdate(root) {
		if err := runCmd(root, env, "buf", "dep", "update"); err != nil {
			return err
		}
	}
	return expandCRUDModels(root, cfg, env)
}
