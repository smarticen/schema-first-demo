package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	sfproto "schema-first-demo/proto"

	"go.yaml.in/yaml/v3"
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

// Sync the same canonical import paths as the framework's Buf module.
// Bind the sf options to the application's own Go packages. The Kratos
// schema keeps its upstream go_package and is never re-generated locally.
func syncOptionSchema(root, name, module string) error {
	raw, err := sfproto.FS.ReadFile(name)
	if err != nil {
		return fmt.Errorf("read embedded %s: %w", name, err)
	}
	if module != "" {
		const prefix = `option go_package = "schema-first-demo/gen/go/`
		if bytes.Count(raw, []byte(prefix)) != 1 {
			return fmt.Errorf("unexpected go_package in %s", name)
		}
		raw = bytes.Replace(raw, []byte(prefix), []byte(`option go_package = "`+module+"/api/"), 1)
	}
	dst := filepath.Join(root, standardProto.deps, name)
	if existing, err := os.ReadFile(dst); err == nil && bytes.Equal(existing, raw) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	return os.WriteFile(dst, raw, 0644)
}

const (
	archProto   = "sf/arch/v2/arch.proto"
	errorsProto = "errors/errors.proto"
)

// SyncCompileTimeProtos installs the architecture and Kratos option schemas.
func SyncCompileTimeProtos(projectDir, goModule string) error {
	if err := syncOptionSchema(projectDir, archProto, goModule); err != nil {
		return err
	}
	return syncOptionSchema(projectDir, errorsProto, "")
}

// bufLockNeedsUpdate reports whether buf.lock is missing or lacks a declared module.
func bufLockNeedsUpdate(projectDir string) bool {
	lockRaw, err := os.ReadFile(filepath.Join(projectDir, "buf.lock"))
	if err != nil {
		return true
	}
	yamlRaw, err := os.ReadFile(filepath.Join(projectDir, "buf.yaml"))
	if err != nil {
		return false
	}
	var cfg struct{ Deps []string }
	var lock struct {
		Deps []struct{ Name, Commit string }
	}
	if yaml.Unmarshal(yamlRaw, &cfg) != nil || yaml.Unmarshal(lockRaw, &lock) != nil {
		return true
	}
	locked := make(map[string]string, len(lock.Deps))
	for _, dep := range lock.Deps {
		locked[dep.Name] = dep.Commit
	}
	for _, dep := range cfg.Deps {
		name, ref, _ := strings.Cut(dep, ":")
		commit, found := locked[name]
		if !found || len(ref) == 32 && ref != commit {
			return true
		}
	}
	return false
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

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}
