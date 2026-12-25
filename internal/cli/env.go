package cli

import (
	"fmt"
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

// SyncSFOptionsProto writes the embedded sf/v1/options.proto into third_party/sf/v1/options.proto,
// binding its go_package to <goModule>/api/sf/v1;sfv1 so generated Go code stays 100% self-contained.
func SyncSFOptionsProto(projectDir, goModule string) error {
	raw, err := sfproto.FS.ReadFile("sf/v1/options.proto")
	if err != nil {
		return fmt.Errorf("read embedded sf/v1/options.proto: %w", err)
	}
	content := string(raw)
	if goModule != "" {
		content = strings.Replace(content, `option go_package = "schema-first-demo/internal/sfopts/sfv1;sfv1";`, fmt.Sprintf(`option go_package = "%s/api/sf/v1;sfv1";`, goModule), 1)
	}
	dst := filepath.Join(projectDir, "third_party", "sf", "v1", "options.proto")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if existing, err := os.ReadFile(dst); err == nil && string(existing) == content {
		return nil
	}
	return os.WriteFile(dst, []byte(content), 0o644)
}

// SyncKratosErrorsProto writes the Kratos v3 errors/errors.proto option schema into
// third_party/errors/errors.proto for protoc-gen-go-errors.
func SyncKratosErrorsProto(projectDir string) error {
	raw, err := sfproto.FS.ReadFile("kratos/errors/errors.proto")
	if err != nil {
		return fmt.Errorf("read embedded kratos errors.proto: %w", err)
	}
	dst := filepath.Join(projectDir, "third_party", "errors", "errors.proto")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if existing, err := os.ReadFile(dst); err == nil && string(existing) == string(raw) {
		return nil
	}
	return os.WriteFile(dst, raw, 0o644)
}

// SyncCompileTimeProtos installs the upstream option schemas consumed by code generation.
func SyncCompileTimeProtos(projectDir, goModule string) error {
	if err := SyncSFOptionsProto(projectDir, goModule); err != nil {
		return err
	}
	return SyncKratosErrorsProto(projectDir)
}

const bufProtovalidateDep = "buf.build/bufbuild/protovalidate"

// EnsureBufProtovalidateDep adds the Protovalidate BSR module to buf.yaml deps when it is missing,
// so existing projects receive the dependency required by buf/validate/validate.proto imports.
// It reports whether buf.yaml was modified.
func EnsureBufProtovalidateDep(projectDir string) (bool, error) {
	path := filepath.Join(projectDir, "buf.yaml")
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	content := string(raw)
	if strings.Contains(content, bufProtovalidateDep) {
		return false, nil
	}
	lines := strings.Split(content, "\n")
	updated := ""
	replaced := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "deps:") && strings.Contains(trimmed, "[") && strings.Contains(trimmed, "]") {
			open := strings.Index(line, "[")
			closeIdx := strings.LastIndex(line, "]")
			inner := strings.TrimSpace(line[open+1 : closeIdx])
			if inner != "" {
				inner += ", "
			}
			line = line[:open+1] + inner + bufProtovalidateDep + line[closeIdx:]
			replaced = true
			updated += line + "\n"
			continue
		}
		updated += line + "\n"
	}
	if !replaced {
		if !strings.HasSuffix(updated, "\n") {
			updated += "\n"
		}
		if strings.Contains(content, "\ndeps:") || strings.HasPrefix(content, "deps:") {
			updated = strings.Replace(updated, "\ndeps:\n", "\ndeps:\n  - "+bufProtovalidateDep+"\n", 1)
			if strings.HasPrefix(updated, "deps:\n") {
				updated = strings.Replace(updated, "deps:\n", "deps:\n  - "+bufProtovalidateDep+"\n", 1)
			}
		} else {
			updated += "deps:\n  - " + bufProtovalidateDep + "\n"
		}
	}
	updated = strings.TrimRight(updated, "\n") + "\n"
	return true, os.WriteFile(path, []byte(updated), 0o644)
}

// bufLockNeedsUpdate reports whether buf.lock is missing or lacks a dependency declared in buf.yaml.
func bufLockNeedsUpdate(projectDir string) bool {
	lockRaw, err := os.ReadFile(filepath.Join(projectDir, "buf.lock"))
	if err != nil {
		return true
	}
	yamlRaw, err := os.ReadFile(filepath.Join(projectDir, "buf.yaml"))
	if err != nil {
		return false
	}
	lock := string(lockRaw)
	for _, line := range strings.Split(string(yamlRaw), "\n") {
		trimmed := strings.TrimSpace(line)
		trimmed = strings.TrimPrefix(trimmed, "- ")
		trimmed = strings.Trim(trimmed, `"',`)
		if strings.HasPrefix(trimmed, "buf.build/") && !strings.Contains(lock, trimmed) {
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
