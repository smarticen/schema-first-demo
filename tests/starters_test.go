//go:build starters

package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"schema-first-demo/internal/cli"
)

// Run exactly the command documented for each fresh application, with no
// dependency on either example's workspace or installed packages.
func TestStarterChecks(t *testing.T) {
	project := filepath.Join(t.TempDir(), "shop")
	newProject := cli.NewRootCommand()
	newProject.SetArgs([]string{"new", project})
	if err := newProject.Execute(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ language, app string }{
		{"go", "api"}, {"go", "worker"}, {"python", "worker"},
		{"typescript", "api"}, {"typescript", "web"},
	} {
		name := tc.language + "-" + tc.app
		t.Run(name, func(t *testing.T) {
			add := cli.NewRootCommand()
			add.SetArgs([]string{"add", "app", tc.app, "apps/" + name, "--lang", tc.language, "-d", project})
			if err := add.Execute(); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("task", "--taskfile", "Taskfile.yml", "check")
			cmd.Dir = filepath.Join(project, "apps", name)
			cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "GOTOOLCHAIN=local")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("task check: %v\n%s", err, out)
			}
		})
	}
}
