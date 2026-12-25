package cli

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/quality"
)

func runDoctorWithOptions(strictQuality bool) error {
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
		{"protoc-gen-go-errors", []string{"--version"}, false},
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

	fmt.Println("\nQuality Shift-Left Tools (optional unless --strict-quality)")
	fmt.Println("-----------------------------------------------------------")
	qMissing := 0
	for _, ts := range quality.DetectTools(buildToolEnv()) {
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
