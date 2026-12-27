package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

// Resolve the baseline in the original checkout, even if the model was
// materialized elsewhere. Read blobs only, without checking out a worktree,
// following symlinks, or copying generated applications into the baseline.
func checkAPIBreaking(source, project string, cfg *ProjectConfig, env []string) error {
	baseline, err := os.MkdirTemp("", "sf-head-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(baseline)
	// Resolve each blob by object ID from one tree snapshot. Paths are
	// relative to source also in a monorepo or linked Git worktree.
	in := sourceProtoPaths(source)
	args := []string{"-C", source, "ls-tree", "-r", "-z", "HEAD", "--"}
	if in == rawModule || in == protoModule {
		args = append(args, in.api)
	} else {
		args = append(args, "proto", "schema/api", "api", "third_party", "internal/conf", "buf.yaml", "buf.lock")
	}
	cmd := exec.Command("git", args...)
	listing, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("cannot read Git HEAD for --breaking in %s: %w", source, err)
	}
	roots := map[string]bool{}
	for row := range bytes.SplitSeq(listing, []byte{0}) {
		meta, name, ok := strings.Cut(string(row), "\t")
		if !ok || (!strings.HasSuffix(name, ".proto") && name != "buf.yaml" && name != "buf.lock") {
			continue
		}
		if in == rawModule || in == protoModule {
			if !strings.HasSuffix(name, ".proto") {
				continue
			}
			rel := strings.TrimPrefix(name, in.api+"/")
			if strings.HasPrefix(rel, "third_party/") {
				name = standardProto.deps + "/" + strings.TrimPrefix(rel, "third_party/")
			} else {
				root := filepath.Join(source, in.api)
				if skipSourcePath(root, rel) {
					continue
				}
				name = standardProto.api + "/" + rel
			}
		}
		fields := strings.Fields(meta)
		if !filepath.IsLocal(name) || len(fields) != 3 || fields[1] != "blob" || fields[0] == "120000" {
			return fmt.Errorf("expected a regular schema file in Git HEAD at %q", name)
		}
		for _, old := range []string{standardProto.api, legacyApp.api, legacySchema.api} {
			if strings.HasPrefix(name, old+"/") {
				roots[old] = true
				break
			}
		}
		if strings.HasPrefix(name, legacySchema.api+"/") {
			name = standardProto.api + strings.TrimPrefix(name, legacySchema.api)
		}
		dest := filepath.Join(baseline, name)
		if err = os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return err
		}
		contents, err := exec.Command("git", "-C", source, "cat-file", "blob", fields[2]).Output()
		if err != nil {
			return fmt.Errorf("read %s in Git HEAD: %w", name, err)
		}
		if err = os.WriteFile(dest, contents, 0644); err != nil {
			return err
		}
	}
	if hasCRUDModels(baseline) {
		roots[standardProto.api] = true
	}
	if len(roots) == 0 {
		return fmt.Errorf("--breaking requires a committed Protobuf API at Git HEAD in %s", source)
	}
	if len(roots) > 1 {
		return fmt.Errorf("multiple Protobuf API roots found at Git HEAD in %s", source)
	}
	// A legacy model and its imports move as a unit. Buf sees the same
	// descriptor paths on both sides of a directory-only migration.
	if roots[legacySchema.api] {
		old := filepath.Join(baseline, legacySchema.deps)
		if dirExists(old) {
			if err = os.Rename(old, filepath.Join(baseline, standardProto.deps)); err != nil {
				return fmt.Errorf("restore Git HEAD model imports: %w", err)
			}
		}
	}
	if !fileExists(filepath.Join(baseline, "buf.yaml")) {
		module := cfg.GoModule
		if cfg.Target == targetTypeScript {
			module = "generated.local"
		}
		if err = prepareAPIWorkspace(baseline, module); err != nil {
			return err
		}
	}
	if err := expandCRUDModels(baseline, cfg, env); err != nil {
		return fmt.Errorf("expand Git HEAD model: %w", err)
	}
	return runCmd(project, env, "buf", "breaking", protoPaths(project).api, "--against", apiRoot(baseline), "--exclude-imports")
}

func skipSourcePath(root, file string) bool {
	for dir := path.Dir(file); dir != "." && dir != "/"; dir = path.Dir(dir) {
		if skipSourceDir(root, dir, "") {
			return true
		}
	}
	return false
}
