package cli

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/quality"
)

func runDoctorWithOptions(strictQuality bool, target, db string) error {
	tools := []struct {
		name string
		args []string
		opt  bool
	}{
		{"node", []string{"--version"}, false},
		{"npm", []string{"--version"}, false},
		{"go", []string{"version"}, false},
		{"git", []string{"--version"}, true},
		{"buf", []string{"--version"}, false},
		{"sqlc", []string{"version"}, false},
		{"wire", []string{"help"}, false},
		{"protoc-gen-go", []string{"--version"}, false},
		{"protoc-gen-go-grpc", []string{"--version"}, false},
		{"protoc-gen-go-http", []string{"--version"}, false},
		{"protoc-gen-go-errors", []string{"--version"}, false},
		{"protoc-gen-openapi", []string{"--help"}, false},
	}

	missing := 0
	gb := goBinDir()
	fmt.Printf("Schema-First toolchain (%s)\n", target)
	fmt.Println("------------------------------------------------")
	for _, t := range tools {
		if t.name == "node" || t.name == "npm" {
			if target == targetGo {
				continue
			}
		} else if target == targetTypeScript && t.name != "git" && t.name != "buf" {
			continue
		}
		if db == "none" && t.name == "sqlc" {
			continue
		}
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
				if t.name == "node" || t.name == "npm" {
					fmt.Printf("  [MISS] %-24s install Node.js 22.13+ or 24+ with npm\n", t.name)
				} else {
					fmt.Printf("  [MISS] %-24s missing (run `sf tools install`)\n", t.name)
				}
				missing++
			}
			continue
		}
		ver := ""
		if out, err := exec.Command(p, t.args...).CombinedOutput(); err == nil {
			ver = strings.TrimSpace(strings.Split(string(out), "\n")[0])
		}
		if t.name == "node" && !compatibleNode(ver) {
			fmt.Printf("  [MISS] %-24s %s (require 22.13+ on v22 or >=24)\n", t.name, ver)
			missing++
			continue
		}
		fmt.Printf("  [OK]   %-24s %s (%s)\n", t.name, ver, p)
	}

	if serverDB(db) {
		if _, err := exec.LookPath("docker"); err != nil {
			fmt.Println("  [MISS] docker is required for isolated Atlas development databases")
			missing++
		} else {
			fmt.Println("  [OK]   docker")
		}
	}
	if (target != targetTypeScript && db != "none") || serverDB(db) {
		if atlas := findAtlasBin(); atlas != "" {
			fmt.Printf("  [OK]   %-24s %s\n", "atlas", atlas)
		} else {
			fmt.Printf("  [MISS] %-24s missing (run `sf tools install`)\n", "atlas")
			missing++
		}
	}
	fmt.Println("\nQuality Shift-Left Tools (optional unless --strict-quality)")
	fmt.Println("-----------------------------------------------------------")
	qMissing := 0
	for _, ts := range quality.DetectTools(buildToolEnv()) {
		if target == targetTypeScript && (ts.Name == "golangci-lint" || ts.Name == "deadcode") {
			continue
		}
		if ts.Available {
			fmt.Printf("  [OK]   %-24s %s (%s)\n", ts.Name, ts.Version, ts.Path)
		} else {
			qMissing++
			tag := "WARN"
			if strictQuality {
				tag = "MISS"
			}
			fmt.Printf("  [%-4s] %-24s missing (%s)\n", tag, ts.Name, ts.InstallHint)
		}
	}

	if missing > 0 {
		return fmt.Errorf("%d required tool(s) missing", missing)
	}
	if strictQuality && qMissing > 0 {
		return fmt.Errorf("%d quality shift-left tool(s) missing", qMissing)
	}
	fmt.Println("\nAll required tools are ready.")
	return nil
}

func compatibleNode(version string) bool {
	var major, minor int
	_, err := fmt.Sscanf(strings.TrimPrefix(version, "v"), "%d.%d", &major, &minor)
	return err == nil && ((major == 22 && minor >= 13) || major >= 24)
}
