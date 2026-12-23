package cli

import (
	"fmt"
	"os/exec"
	"strings"
)

func runDoctor() error {
	tools := []struct {
		name string
		args []string
		opt  bool
	}{
		{"go", []string{"version"}, false},
		{"node", []string{"--version"}, false},
		{"pnpm", []string{"--version"}, false},
		{"git", []string{"--version"}, true},
		{"buf", []string{"--version"}, false},
		{"sqlc", []string{"version"}, false},
		{"tbls", []string{"version"}, false},
		{"goverter", []string{"version"}, false},
		{"protoc-gen-go", []string{"--version"}, false},
		{"protoc-gen-go-http", []string{"--version"}, true},
		{"protoc-gen-go-grpc", []string{"--version"}, true},
		{"protoc-gen-connect-go", []string{"--version"}, false},
		{"protoc-gen-connect-openapi", []string{"-version"}, false},
	}

	missing := 0
	fmt.Println("Schema-First Toolchain Doctor")
	fmt.Println("-----------------------------")
	for _, t := range tools {
		p, err := exec.LookPath(t.name)
		if err != nil {
			if t.opt {
				fmt.Printf("  [WARN] %-28s missing (optional)\n", t.name)
			} else {
				fmt.Printf("  [MISS] %-28s missing (run `sf tools install`)\n", t.name)
				missing++
			}
			continue
		}
		ver := ""
		if out, err := exec.Command(t.name, t.args...).CombinedOutput(); err == nil {
			ver = strings.TrimSpace(strings.Split(string(out), "\n")[0])
		}
		fmt.Printf("  [OK]   %-28s %s (%s)\n", t.name, ver, p)
	}

	if atlas := findAtlasBin(); atlas != "" {
		fmt.Printf("  [OK]   %-28s %s\n", "atlas", atlas)
	} else {
		fmt.Printf("  [MISS] %-28s missing (run `sf tools install`)\n", "atlas")
		missing++
	}

	if out, err := exec.Command("node", "--version").Output(); err == nil {
		v := strings.TrimSpace(string(out))
		if strings.HasPrefix(v, "v22.") {
			fmt.Printf("  [NOTE] Node %s detected — templates pin astro@^5.18.0 + starlight@0.37.7 for compatibility.\n", v)
		}
	}

	if missing > 0 {
		return fmt.Errorf("%d required tool(s) missing", missing)
	}
	fmt.Println("\nAll required tools are ready.")
	return nil
}
