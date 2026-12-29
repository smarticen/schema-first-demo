package cli

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"schema-first-demo/internal/backend"
)

func toolTarget(dir, target string) (string, string, error) {
	if err := validateTarget(target); err != nil {
		return "", "", err
	}
	if target == "" && fileExists(filepath.Join(dir, "sf.yaml")) {
		cfg, err := LoadConfig(dir)
		if err != nil {
			return "", "", err
		}
		return cfg.Target, cfg.DB, nil
	}
	if target == "" {
		target = targetGo
	}
	return target, "sqlite", nil
}

func requestedTools(dir, target, db string) (string, string, error) {
	lang, current, err := toolTarget(dir, target)
	if err != nil || db == "" {
		return lang, current, err
	}
	if !serverDB(db) && db != "sqlite" && db != dbNone {
		return "", "", fmt.Errorf("unsupported db %q", db)
	}
	return lang, db, nil
}

func runToolsInstall(target, db string) error {
	plan, err := backend.Resolve(target)
	if err != nil {
		return err
	}
	pkgs := []struct {
		bin string
		mod string
	}{
		{"buf", "github.com/bufbuild/buf/cmd/buf@v1.76.0"},
		{"sqlc", "github.com/sqlc-dev/sqlc/cmd/sqlc@v1.32.0"},
		{"wire", "github.com/google/wire/cmd/wire@v0.7.0"},
		{"protoc-gen-go", "google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12"},
		{"protoc-gen-go-grpc", "google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.2"},
		{"protoc-gen-go-http", "github.com/go-kratos/kratos/cmd/protoc-gen-go-http/v3@v3.0.0-20261123032133-56cfd65deee9"},
		{"protoc-gen-go-errors", "github.com/go-kratos/kratos/cmd/protoc-gen-go-errors/v3@v3.0.0-20261123032133-56cfd65deee9"},
		{"protoc-gen-openapi", "github.com/google/gnostic/cmd/protoc-gen-openapi@v0.7.1"},
	}
	env := buildToolEnv()
	gb := goBinDir()
	for _, p := range pkgs {
		if !plan.UsesTool(p.bin, db) {
			continue
		}
		if path, err := exec.LookPath(p.bin); err == nil {
			fmt.Printf("[OK] %s already installed: %s\n", p.bin, path)
			continue
		}
		if gb != "" {
			if cand := filepath.Join(gb, exeName(p.bin)); fileExists(cand) {
				fmt.Printf("[OK] %s already installed: %s\n", p.bin, cand)
				continue
			}
		}
		if !plan.GoModule() {
			fmt.Println("[INSTALL] Buf CLI from npm (@bufbuild/buf)")
			if err := runCmd(".", env, "npm", "install", "--global", "@bufbuild/buf@1.76.0", "--no-fund", "--no-audit"); err != nil {
				return err
			}
			continue
		}
		fmt.Printf("[INSTALL] %s (%s)...\n", p.bin, p.mod)
		if err := runCmd(".", env, "go", "install", p.mod); err != nil {
			return err
		}
	}

	if !plan.UsesTool("atlas", db) {
		return nil
	}
	if findAtlasBin() != "" {
		fmt.Printf("[OK] atlas already installed: %s\n", findAtlasBin())
		return nil
	}
	if gb == "" {
		return fmt.Errorf("could not determine GOPATH/bin for atlas installation")
	}
	if err := os.MkdirAll(gb, 0o755); err != nil {
		return err
	}
	goos, goarch := runtime.GOOS, runtime.GOARCH
	url := fmt.Sprintf("https://release.ariga.io/atlas/atlas-%s-%s-v1.4.0", goos, goarch)
	if goos == "windows" {
		url += ".exe"
	}
	dest := filepath.Join(gb, exeName("atlas"))
	fmt.Printf("[DOWNLOAD] %s -> %s\n", url, dest)
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download atlas failed: HTTP %d", resp.StatusCode)
	}
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	if _, err := io.Copy(out, resp.Body); err != nil {
		return err
	}
	fmt.Printf("[OK] atlas installed at %s\n", dest)
	return nil
}

func runQualityToolsInstall(target string) error {
	plan, err := backend.Resolve(target)
	if err != nil {
		return err
	}
	pkgs := []struct {
		bin string
		mod string
	}{
		{"golangci-lint", "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest"},
		{"deadcode", "golang.org/x/tools/cmd/deadcode@latest"},
		{"lefthook", "github.com/evilmartians/lefthook@latest"},
	}
	env := buildToolEnv()
	gb := goBinDir()
	for _, p := range pkgs {
		if !plan.GoModule() {
			continue
		}
		if path, err := exec.LookPath(p.bin); err == nil {
			fmt.Printf("[OK] %s already installed: %s\n", p.bin, path)
			continue
		}
		if gb != "" {
			if cand := filepath.Join(gb, exeName(p.bin)); fileExists(cand) {
				fmt.Printf("[OK] %s already installed: %s\n", p.bin, cand)
				continue
			}
		}
		fmt.Printf("[INSTALL] %s (%s)...\n", p.bin, p.mod)
		if err := runCmd(".", env, "go", "install", p.mod); err != nil {
			return err
		}
	}
	fmt.Println("\nOptional cross-language quality tools (install as needed):")
	fmt.Println("  - gitleaks : https://github.com/gitleaks/gitleaks#installing")
	fmt.Println("  - jscpd    : npm i -g jscpd")
	fmt.Println("  - ast-grep : npm i -g @ast-grep/cli (or cargo install ast-grep)")
	fmt.Println("  - lizard   : pip install lizard")
	fmt.Println("  - semgrep  : pip install semgrep")
	return nil
}
