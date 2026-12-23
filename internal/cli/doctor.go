package cli

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

func runDoctor() error {
	tools := []struct {
		name string
		args []string
		opt  bool
	}{
		{"go", []string{"version"}, false},
		{"git", []string{"--version"}, true},
		{"buf", []string{"--version"}, false},
		{"sqlc", []string{"version"}, false},
		{"wire", []string{"help"}, false},
		{"protoc-gen-go", []string{"--version"}, false},
		{"protoc-gen-go-grpc", []string{"--version"}, false},
		{"protoc-gen-go-http", []string{"--version"}, false},
		{"protoc-gen-openapi", []string{"--help"}, false},
	}

	missing := 0
	gb := goBinDir()
	fmt.Println("Schema-First (kratos-layout v3) Toolchain Doctor")
	fmt.Println("------------------------------------------------")
	for _, t := range tools {
		p, err := exec.LookPath(t.name)
		if err != nil && gb != "" {
			cand := filepath.Join(gb, exeName(t.name))
			if fileExists(cand) {
				p = cand
				err = nil
			}
		}
		if err != nil {
			if t.opt {
				fmt.Printf("  [WARN] %-24s missing (optional)\n", t.name)
			} else {
				fmt.Printf("  [MISS] %-24s missing (run `sf tools install`)\n", t.name)
				missing++
			}
			continue
		}
		ver := ""
		if out, err := exec.Command(p, t.args...).CombinedOutput(); err == nil {
			ver = strings.TrimSpace(strings.Split(string(out), "\n")[0])
		}
		fmt.Printf("  [OK]   %-24s %s (%s)\n", t.name, ver, p)
	}

	if atlas := findAtlasBin(); atlas != "" {
		fmt.Printf("  [OK]   %-24s %s\n", "atlas", atlas)
	} else {
		fmt.Printf("  [MISS] %-24s missing (run `sf tools install`)\n", "atlas")
		missing++
	}

	if missing > 0 {
		return fmt.Errorf("%d required tool(s) missing", missing)
	}
	fmt.Println("\nAll required tools are ready.")
	return nil
}
