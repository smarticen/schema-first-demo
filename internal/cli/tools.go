package cli

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func runToolsInstall() error {
	pkgs := []struct {
		bin string
		mod string
	}{
		{"buf", "github.com/bufbuild/buf/cmd/buf@v1.76.0"},
		{"sqlc", "github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1"},
		{"tbls", "github.com/k1LoW/tbls@v1.97.0"},
		{"task", "github.com/go-task/task/v3/cmd/task@v3.45.5"},
		{"protoc-gen-go", "google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12"},
		{"protoc-gen-go-http", "github.com/go-kratos/kratos/cmd/protoc-gen-go-http/v3@v3.0.0-20261123032133-56cfd65deee9"},
		{"protoc-gen-go-grpc", "google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.0"},
		{"protoc-gen-connect-go", "connectrpc.com/connect/v2/cmd/protoc-gen-connect-go@v2.2.0"},
		{"protoc-gen-connect-openapi", "connectrpc.com/protoc-gen-connect-openapi@v0.31.0"},
		{"goverter", "github.com/jmattheis/goverter/cmd/goverter@v1.11.1"},
	}
	env := buildToolEnv()
	for _, p := range pkgs {
		if path, err := exec.LookPath(p.bin); err == nil {
			fmt.Printf("[OK] %s already installed: %s\n", p.bin, path)
			continue
		}
		fmt.Printf("[INSTALL] %s (%s)...\n", p.bin, p.mod)
		if err := runCmd(".", env, "go", "install", p.mod); err != nil {
			return err
		}
	}

	if findAtlasBin() != "" {
		fmt.Printf("[OK] atlas already installed: %s\n", findAtlasBin())
		return nil
	}
	gb := goBinDir()
	if gb == "" {
		return fmt.Errorf("could not determine GOPATH/bin for atlas installation")
	}
	if err := os.MkdirAll(gb, 0o755); err != nil {
		return err
	}
	goos, goarch := runtime.GOOS, runtime.GOARCH
	url := fmt.Sprintf("https://release.ariga.io/atlas/atlas-%s-%s-v0.38.0", goos, goarch)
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
