// Package goprobe observes compiled Go artifacts without regenerating them.
// The probe imports the target application's packages. Use trusted inputs only.
package goprobe

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"text/template"
)

//go:embed observer.go.tmpl
var observer string

type apiPackage struct {
	Import, Alias   string
	Files, Policies []string
}

type constructor struct {
	Name, Kind string
}

type build struct {
	Constructors []constructor
	Runtime      []byte
	Module       string
	API          []apiPackage
	Imports      []string
	Errors       []errorHelper
	Connect      bool
	Access       []challenge
	Bindings     bindings
}

func (b build) compileArgs(overlay, exe, target string) []string {
	// Policy middleware is identified by its API package and constructor.
	// When inlined into a registrar, its closure acquires the caller's package
	// and name. Preserve the callee symbol only in this probe's server build.
	noInline := "-gcflags=" + b.Module + "/internal/server=-l"
	return []string{"-buildvcs=false", noInline, "-overlay=" + overlay, "-o", exe, target}
}

// Only inspect Go files selected for this build, including their build tags.
// The overlay puts the probe inside the application's import boundary without
// writing to that directory. A private modfile also isolates go.sum repairs.
func observe(ctx context.Context, dir string, b build) (observation, error) {
	var out observation
	tmp, err := os.MkdirTemp("", "sf-goprobe-")
	if err != nil {
		return out, err
	}
	defer os.RemoveAll(tmp)
	for _, name := range []string{"go.mod", "go.sum"} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if name == "go.sum" && os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return out, err
		}
		if err = os.WriteFile(filepath.Join(tmp, name), raw, 0600); err != nil {
			return out, err
		}
	}
	run := func(verb string, args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "go", append([]string{verb, "-modfile=" + filepath.Join(tmp, "go.mod")}, args...)...)
		cmd.Dir = dir
		return output(cmd, "go "+verb)
	}
	args := []string{"-json=ImportPath,Dir,GoFiles", "./api/...", "./internal/server", "./internal/service"}
	runtimePath := filepath.Join(dir, "internal", "biz", "arch_runtime_gen.go")
	if _, err := os.Stat(runtimePath); err == nil {
		args = append(args, "./internal/biz")
	} else if !os.IsNotExist(err) {
		return out, err
	}
	raw, err := run("list", args...)
	if err != nil {
		return out, err
	}
	if err = b.scan(raw); err != nil {
		return out, err
	}
	out.runtime = b.Runtime
	aliases := make(map[string]string, len(b.API))
	for _, pkg := range b.API {
		aliases[pkg.Import] = pkg.Alias
	}
	for i, helper := range b.Errors {
		if aliases[helper.Import] == "" || !token.IsIdentifier("Error"+helper.Name) {
			return out, fmt.Errorf("cannot resolve %s.Error%s", helper.Import, helper.Name)
		}
		b.Errors[i].Alias = aliases[helper.Import]
	}
	out.bindings = b.Bindings
	var main bytes.Buffer
	if err = template.Must(template.New("observer").Parse(observer)).Execute(&main, b); err != nil {
		return out, err
	}
	src := filepath.Join(tmp, "main.go")
	if err = os.WriteFile(src, main.Bytes(), 0600); err != nil {
		return out, err
	}
	virt := "./cmd/" + filepath.Base(tmp)
	overlay := filepath.Join(tmp, "overlay.json")
	replace := map[string]string{virt + "/main.go": src}
	if b.Connect || len(b.Access) > 0 {
		// Expose the actual unexported adapters without changing the project.
		bridge := filepath.Join(tmp, "bridge.go")
		method := "package server\n"
		if b.Connect {
			method += `import "connectrpc.com/connect"
`
		}
		if len(b.Access) > 0 {
			method += `var SFObserveChain = (*Registrar).requestChain
`
		}
		if b.Connect {
			method += `func SFObserveConnectError(err error) *connect.Error {
	return connectError(err).(*connect.Error)
}
`
		}
		if err = os.WriteFile(bridge, []byte(method), 0600); err != nil {
			return out, err
		}
		replace["./internal/server/"+filepath.Base(tmp)+".go"] = bridge
	}
	data, err := json.Marshal(map[string]any{"Replace": replace})
	if err != nil {
		return out, err
	}
	if err = os.WriteFile(overlay, data, 0600); err != nil {
		return out, err
	}
	// Run the trusted project's initializers with a temporary working directory
	// as well. A relative log or data path cannot then pollute the project.
	exe := filepath.Join(tmp, "observer.exe")
	if _, err = run("build", b.compileArgs(overlay, exe, virt)...); err != nil {
		return out, err
	}
	result := filepath.Join(tmp, "observation.json")
	cmd := exec.CommandContext(ctx, exe, result)
	cmd.Dir = tmp
	if _, err = output(cmd, "compiled Go probe"); err != nil {
		return out, err
	}
	raw, err = os.ReadFile(result)
	if err != nil {
		return out, err
	}
	out.raw = raw
	if err = json.Unmarshal(raw, &out); err != nil {
		return out, err
	}
	if len(out.GRPC) > 0 || len(out.Middleware) > 0 {
		for _, fn := range []string{"NewHTTPServer", "NewGRPCServer"} {
			if !out.middleware[fn] {
				return out, fmt.Errorf("cannot verify policy middleware attachment and input validation in %s", fn)
			}
		}
	}
	return out, nil
}

func output(cmd *exec.Cmd, label string) ([]byte, error) {
	cmd.Env = append(cmd.Environ(), "GOWORK=off", "GOFLAGS=-mod=readonly")
	raw, err := cmd.Output()
	if e, ok := err.(*exec.ExitError); ok {
		return nil, fmt.Errorf("%s: %w: %s", label, err, bytes.TrimSpace(e.Stderr))
	}
	return raw, err
}

func (b *build) scan(raw []byte) error {
	set := token.NewFileSet()
	dec := json.NewDecoder(bytes.NewReader(raw))
	for dec.More() {
		var p struct {
			ImportPath, Dir string
			GoFiles         []string
		}
		if err := dec.Decode(&p); err != nil {
			return err
		}
		if p.ImportPath == b.Module+"/internal/biz" {
			if err := b.readRuntime(set, p.Dir, p.GoFiles); err != nil {
				return err
			}
			continue
		}
		api := apiPackage{Import: p.ImportPath, Alias: fmt.Sprintf("api%d", len(b.API))}
		server := p.ImportPath == b.Module+"/internal/server"
		service := p.ImportPath == b.Module+"/internal/service"
		for _, name := range p.GoFiles {
			if !server && !service && !strings.HasSuffix(name, ".pb.go") {
				continue
			}
			f, err := parser.ParseFile(set, filepath.Join(p.Dir, name), nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			if service {
				b.Bindings.scanService(f)
				continue
			}
			if server || strings.HasSuffix(name, "_http.pb.go") || strings.HasSuffix(name, "_grpc.pb.go") {
				b.Bindings.scan(f, p.ImportPath, server)
			}
			if server {
				continue
			}
			for _, decl := range f.Decls {
				list, ok := decl.(*ast.GenDecl)
				if !ok || list.Tok != token.VAR {
					continue
				}
				for _, spec := range list.Specs {
					v := spec.(*ast.ValueSpec)
					for _, n := range v.Names {
						if typ, ok := v.Type.(*ast.SelectorExpr); ok && typ.Sel.Name == "FileDescriptor" && strings.HasPrefix(n.Name, "File_") {
							api.Files = append(api.Files, n.Name)
						}
						if strings.HasSuffix(name, "_policy.pb.go") && strings.HasSuffix(n.Name, "Policies") {
							api.Policies = append(api.Policies, n.Name)
						}
					}
				}
			}
		}
		if len(api.Files)+len(api.Policies) > 0 {
			b.API = append(b.API, api)
		}
	}
	return nil
}

// Keep a separate copy of the actual build-selected source. Only exported
// declarations supply symbols to link, never capacities or service names.
func (b *build) readRuntime(set *token.FileSet, dir string, files []string) error {
	const name = "arch_runtime_gen.go"
	if !slices.Contains(files, name) {
		return fmt.Errorf("%s excluded by current Go build", name)
	}
	path := filepath.Join(dir, name)
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	file, err := parser.ParseFile(set, path, raw, parser.SkipObjectResolution)
	if err != nil {
		return err
	}
	b.Runtime = raw
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "New") {
			continue
		}
		for _, kind := range []string{"LocalPipeline", "CellStage", "Mailbox"} {
			if strings.HasSuffix(fn.Name.Name, kind) {
				b.Constructors = append(b.Constructors, constructor{Name: fn.Name.Name, Kind: kind})
			}
		}
	}
	return nil
}
