package cli

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	sfproto "schema-first-demo/proto"
)

func exeName(base string) string {
	if runtime.GOOS == "windows" {
		return base + ".exe"
	}
	return base
}

func goBinDir() string {
	if b := os.Getenv("GOBIN"); b != "" {
		return b
	}
	out, err := exec.Command("go", "env", "GOPATH").Output()
	if err == nil {
		gp := strings.TrimSpace(string(out))
		if gp != "" {
			return filepath.Join(gp, "bin")
		}
	}
	return ""
}

// buildToolEnv adds GOPATH/bin and the directory containing the running sf binary to PATH.
// Completely independent of any SF_ROOT repository!
func buildToolEnv() []string {
	sep := string(os.PathListSeparator)
	var extra []string
	if exe, err := os.Executable(); err == nil {
		extra = append(extra, filepath.Dir(exe))
	}
	if gb := goBinDir(); gb != "" {
		extra = append(extra, gb)
	}
	newPath := strings.Join(extra, sep) + sep + os.Getenv("PATH")
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(strings.ToUpper(kv), "PATH=") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "PATH="+newPath)
}

func findAtlasBin() string {
	if p, err := exec.LookPath("atlas"); err == nil {
		return p
	}
	if exe, err := os.Executable(); err == nil {
		cand := filepath.Join(filepath.Dir(exe), exeName("atlas"))
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}
	if gb := goBinDir(); gb != "" {
		cand := filepath.Join(gb, exeName("atlas"))
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}
	return ""
}

// findInAncestorNodeModules resolves JS tooling upward from startDir (works for both standalone
// projects and workspace examples without hardcoding any platform root).
func findInAncestorNodeModules(startDir string, relPath string) (string, error) {
	dir, err := filepath.Abs(startDir)
	if err != nil {
		return "", err
	}
	for {
		cand := filepath.Join(dir, "node_modules", relPath)
		if _, err := os.Stat(cand); err == nil {
			return cand, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", fmt.Errorf("missing node_modules/%s above %s (run pnpm install)", filepath.ToSlash(relPath), startDir)
}

func runCmd(dir string, env []string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}

// SyncPlatformProtos extracts embedded meta/v1 & common/v1 protos into <project>/<buf_dir>/.sf-proto.
func SyncPlatformProtos(projectDir string, cfg *ProjectConfig) error {
	destRoot := filepath.Join(projectDir, cfg.Schema.BufDir, ".sf-proto")
	if err := os.RemoveAll(destRoot); err != nil {
		return fmt.Errorf("clean %s: %w", destRoot, err)
	}
	return fs.WalkDir(sfproto.FS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(p) != ".proto" {
			return err
		}
		data, err := fs.ReadFile(sfproto.FS, p)
		if err != nil {
			return err
		}
		target := filepath.Join(destRoot, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}
