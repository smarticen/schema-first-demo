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
		content = strings.Replace(content, `option go_package = "sf/v1;sfv1";`, fmt.Sprintf(`option go_package = "%s/api/sf/v1;sfv1";`, goModule), 1)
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
