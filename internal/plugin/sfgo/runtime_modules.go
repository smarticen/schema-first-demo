package sfgo

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

// Optional runtimes can be added well after the first go mod tidy. Seed only
// their actual imports, so an overridden template can use a different library.
func RuntimeModuleArgs(dir string) ([]string, error) {
	var imports []string
	for _, name := range []string{"arch_runtime_gen.go", "arch_behavior_gen.go", "arch_effects_gen.go"} {
		source := filepath.Join(dir, "internal", "biz", name)
		file, err := parser.ParseFile(token.NewFileSet(), source, nil, parser.ImportsOnly)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, spec := range file.Imports {
			path, _ := strconv.Unquote(spec.Path.Value)
			imports = append(imports, path)
		}
	}
	if len(imports) == 0 {
		return nil, nil
	}
	imported := func(path string) bool {
		for _, name := range imports {
			if name == path || strings.HasPrefix(name, path+"/") {
				return true
			}
		}
		return false
	}
	// Existing version choices and local forks belong to the application.
	modPath := filepath.Join(dir, "go.mod")
	data, err := os.ReadFile(modPath)
	if err != nil {
		return nil, err
	}
	mod, err := modfile.Parse(modPath, data, nil)
	if err != nil {
		return nil, err
	}
	configured := map[string]bool{}
	for _, dep := range mod.Require {
		configured[dep.Mod.Path] = true
	}
	for _, dep := range mod.Replace {
		configured[dep.Old.Path] = true
	}
	for _, dep := range mod.Exclude {
		configured[dep.Mod.String()] = true
	}
	args := []string{"mod", "edit"}
	for _, dep := range []module.Version{
		{Path: "golang.org/x/sync", Version: "v0.25.0"},
		{Path: "github.com/qmuntal/stateless", Version: "v1.8.0"},
		{Path: "github.com/reugn/go-streams", Version: "v0.13.0"},
		{Path: "github.com/smarty/go-disruptor", Version: "v0.5.0"},
		{Path: "github.com/asynkron/protoactor-go", Version: "v0.0.0-20261230144113-1abe3223ebd3"},
	} {
		pin := dep.String()
		if imported(dep.Path) && !configured[dep.Path] && !configured[pin] {
			args = append(args, "-require="+pin)
		}
	}
	if len(args) == 2 {
		return nil, nil
	}
	return args, nil
}
