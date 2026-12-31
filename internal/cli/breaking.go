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
	if in != standardProto {
		args = append(args, in.api)
	} else {
		args = append(args, in.api, crudModels, in.conf, in.deps, "buf.yaml", "buf.lock")
	}
	cmd := exec.Command("git", args...)
	listing, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("cannot read Git HEAD for --breaking in %s: %w", source, err)
	}
	for row := range bytes.SplitSeq(listing, []byte{0}) {
		meta, name, ok := strings.Cut(string(row), "\t")
		if !ok || (!strings.HasSuffix(name, ".proto") && name != "buf.yaml" && name != "buf.lock") {
			continue
		}
		if in != standardProto {
			if !strings.HasSuffix(name, ".proto") {
				continue
			}
			rel := strings.TrimPrefix(name, in.api+"/")
			if dep, ok := strings.CutPrefix(name, in.deps+"/"); ok {
				name = standardProto.deps + "/" + dep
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
	if !dirExists(apiRoot(baseline)) && !hasCRUDModels(baseline) {
		return fmt.Errorf("--breaking requires a committed Protobuf API at Git HEAD in %s", source)
	}
	if !fileExists(filepath.Join(baseline, "buf.yaml")) {
		module := cfg.GoModule
		if cfg.plan().NodeServer() {
			module = "generated.local"
		}
		if err = prepareAPIWorkspace(baseline, module); err != nil {
			return err
		}
	}
	if err := expandCRUDModels(baseline, cfg, env); err != nil {
		return fmt.Errorf("expand Git HEAD model: %w", err)
	}
	return runCmd(project, env, "buf", "breaking", standardProto.api, "--against", apiRoot(baseline), "--exclude-imports")
}

func skipSourcePath(root, file string) bool {
	for dir := path.Dir(file); dir != "." && dir != "/"; dir = path.Dir(dir) {
		if skipSourceDir(root, dir, "") {
			return true
		}
	}
	return false
}
