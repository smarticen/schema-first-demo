package cli

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"schema-first-demo/internal/archir"
	"schema-first-demo/templates"

	"go.yaml.in/yaml/v3"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

const tsPlan = "buf.gen.typescript.yaml"

// A layout export preserves the templates that sf new renders in a project.
func installTypeScriptScaffold(root string, data projectTemplateData, export bool) error {
	install := func(name string, raw []byte) error {
		rel := name
		if !export {
			rel = strings.TrimSuffix(name, ".tmpl")
		}
		dst := filepath.Join(root, rel)
		if fileExists(dst) {
			return nil
		}
		return writeTemplateFile(dst, raw, name != rel, data, "", rel)
	}
	for _, name := range []string{"buf.lock", ".gitignore", ".gitleaks.toml", ".jscpd.json.tmpl"} {
		raw, err := templates.FS.ReadFile("kratos-layout/" + name)
		if err != nil {
			return err
		}
		if err := install(name, raw); err != nil {
			return err
		}
	}
	if !data.Todo {
		return nil
	}
	return templates.Walk([]string{"todo/go/proto/api"}, func(name string, raw []byte) error {
		return install("proto/api/"+name, raw)
	})
}

// No Go skeleton or Go compiler is needed for a Node-only application.
func newTypeScriptApp(root string, data projectTemplateData) error {
	if err := installTypeScriptScaffold(root, data, false); err != nil {
		return err
	}
	if err := prepareAPIWorkspace(root, "generated.local"); err != nil {
		return err
	}
	if data.Todo {
		if err := installWebLayout(root, "web", true); err != nil {
			return err
		}
	}
	values := map[string]string{"name": data.Name, "target": targetTypeScript}
	if serverDB(data.DB) {
		values["db"] = data.DB
	}
	cfg, err := yaml.Marshal(values)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(root, "sf.yaml"), cfg, 0644); err != nil {
		return err
	}
	return nil
}

func copyEmbeddedOnce(src, dest string) error {
	if fileExists(dest) {
		return nil
	}
	raw, err := templates.FS.ReadFile(src)
	if err != nil {
		return err
	}
	switch src {
	case "typescript/buf.yaml", "typescript/" + tsPlan, "kratos-layout/buf.yaml", "kratos-layout/buf.gen.yaml":
		raw = stockBufPlan(filepath.Dir(dest), raw)
	}
	if err = os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return err
	}
	return os.WriteFile(dest, raw, 0644)
}

// Only the Todo starter and its exported layout include these sources.
func installWebLayout(root, dir string, node bool) error {
	if err := installWebAssets(root, dir, node); err != nil {
		return err
	}
	web := filepath.Join(root, dir)
	if err := copyLayoutOnce("todo/web", web); err != nil || !node {
		return err
	}
	for _, part := range []string{"server", "test"} {
		if err := copyLayoutOnce("todo/node/"+part, filepath.Join(web, part)); err != nil {
			return err
		}
	}
	return copyEmbeddedOnce("todo/node/README.md", filepath.Join(root, "README.md"))
}

func installWebAssets(root, dir string, node bool) error {
	return fs.WalkDir(templates.FS, "typescript", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel := strings.TrimPrefix(path, "typescript/")
		if strings.HasPrefix(rel, "console/") || (!node && strings.HasPrefix(rel, "server/")) {
			return nil
		}
		switch rel {
		case "buf.yaml", "api-config.ts":
			return nil
		case tsPlan:
			return copyEmbeddedOnce(path, filepath.Join(root, rel))
		}
		return copyEmbeddedOnce(path, filepath.Join(root, dir, filepath.FromSlash(rel)))
	})
}

// A schema-only service starts with a usable client and an editable entry
// point. The stock manifest may already exist in a previously headless app.
// Never turn a custom SDK workspace or a private worker into a website.
func installRPCWeb(root string, cfg *ProjectConfig, arch *archir.Architecture) error {
	if !slices.ContainsFunc(arch.Cells, func(c *archir.Cell) bool {
		return c.IsInput() && !c.Internal && c.Deployment.Language == cfg.language() && len(c.RPCInputs) != 0
	}) || filepath.Clean(cfg.Web.DistDir) != filepath.Join(cfg.Web.Dir, "dist") {
		return nil
	}
	web := filepath.Join(root, cfg.Web.Dir)
	for _, path := range []string{"index.html", "src/main.tsx", "src/main.jsx", "src/main.ts", "src/main.js",
		"src/rpc.ts", "src/session.tsx", "test/rpc.test.mjs"} {
		if fileExists(filepath.Join(web, path)) {
			return nil
		}
	}
	for _, path := range []string{"package.json", "tsconfig.json"} {
		current, err := os.ReadFile(filepath.Join(web, path))
		if err != nil {
			return err
		}
		stock, err := templates.FS.ReadFile("typescript/" + path)
		if err != nil {
			return err
		}
		if !bytes.Equal(current, stock) {
			return nil
		}
	}
	if err := copyLayoutOnce("typescript/console", web); err != nil {
		return err
	}
	// installNodeServer owns the runtime; the console only needs the shared UI.
	return installWebAssets(root, cfg.Web.Dir, false)
}

func ensureWebDeps(web string, node bool, env []string) error {
	manifest := filepath.Join(web, "package.json")
	if !fileExists(manifest) {
		files := []string{"package-lock.json", "tsconfig.json", "biome.json"}
		if node {
			files = append(files, "server/package.json")
		}
		for _, name := range append(files, "package.json") {
			if err := copyEmbeddedOnce("typescript/"+name, filepath.Join(web, name)); err != nil {
				return err
			}
		}
	}
	digest := sha256.New()
	manifests := []string{"package.json", "package-lock.json"}
	if fileExists(filepath.Join(web, "server", "package.json")) {
		manifests = append(manifests, "server/package.json")
	}
	if node {
		for _, db := range []string{"postgres", "mysql"} {
			name := "server/db/" + db + "/package.json"
			if fileExists(filepath.Join(web, name)) {
				manifests = append(manifests, name)
			}
		}
	}
	for _, name := range manifests {
		data, err := os.ReadFile(filepath.Join(web, name))
		if err != nil {
			return fmt.Errorf("TypeScript requires %s in %s: %w", name, web, err)
		}
		digest.Write(data)
	}
	stamp := filepath.Join(web, "node_modules", ".sf-installed")
	previous, _ := os.ReadFile(stamp)
	if bytes.Equal(previous, digest.Sum(nil)) && fileExists(filepath.Join(web, esPlugin)) {
		return nil
	}
	if err := runCmd(web, env, "npm", "ci", "--include=dev", "--ignore-scripts", "--no-fund", "--no-audit"); err != nil {
		return err
	}
	if !fileExists(filepath.Join(web, esPlugin)) {
		return fmt.Errorf("missing @bufbuild/protoc-gen-es in %s", web)
	}
	return os.WriteFile(stamp, digest.Sum(nil), 0644)
}

const (
	esPlugin    = "node_modules/@bufbuild/protoc-gen-es/bin/protoc-gen-es"
	queryPlugin = "node_modules/@connectrpc/protoc-gen-connect-query/bin/protoc-gen-connect-query"
)

// Only SDK generators write to the staging tree. Additional plugins run
// under Buf with their own output paths, options and generation strategies.
type tsBufPlans struct {
	sdk, extra []byte
}

// Protobuf-ES needs include_imports to emit cross-package message types.
// Remove unrelated imported RPCs and private services at descriptor level,
// keeping even messages declared in the same file as an excluded service.
func tsExcludedServices(fds *descriptorpb.FileDescriptorSet, arch *archir.Architecture) []string {
	var excluded []string
	for _, f := range fds.File {
		pkg := protoreflect.FullName(f.GetPackage())
		for _, service := range f.Service {
			name := string(pkg.Append(protoreflect.Name(service.GetName())))
			if cell := arch.CellByFullName[name]; cell == nil || cell.Internal {
				excluded = append(excluded, name)
			}
		}
	}
	slices.Sort(excluded)
	return excluded
}

func tsGenerationPlan(root, web, exe, overrides string, excluded []string, node bool, db string) (tsBufPlans, error) {
	var result tsBufPlans
	path := filepath.Join(root, tsPlan)
	if err := copyEmbeddedOnce("typescript/"+tsPlan, path); err != nil {
		return result, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return result, err
	}
	var plan map[string]any
	if err := yaml.Unmarshal(raw, &plan); err != nil {
		return result, err
	}
	plugins, _ := plan["plugins"].([]any)
	var sdk, extra []any
	for _, raw := range plugins {
		p, ok := raw.(map[string]any)
		if !ok {
			return result, fmt.Errorf("invalid plugin in %s", path)
		}
		if !node && isDefaultTopology(p) {
			// A full-stack app already runs topology from its Go plan.
			goPlan, err := readGoBufPlan(root, targetFullStack)
			if err != nil {
				return result, err
			}
			if goPlan.hasDefaultTopology() {
				continue
			}
		}
		managed, err := configureTSPlugin(p, web, exe, overrides, excluded, node, db)
		if err != nil {
			return result, err
		}
		if managed {
			p["out"] = "gen"
			sdk = append(sdk, p)
			continue
		}
		out, _ := p["out"].(string)
		if !filepath.IsLocal(out) {
			return result, fmt.Errorf("plugin output %q in %s must be within the project", out, path)
		}
		extra = append(extra, p)
	}
	if len(sdk) == 0 {
		return result, fmt.Errorf("%s has no SDK plugins", path)
	}
	plan["clean"] = false
	plan["plugins"] = sdk
	if result.sdk, err = yaml.Marshal(plan); err != nil {
		return result, err
	}
	if len(extra) > 0 {
		plan["plugins"] = extra
		result.extra, err = yaml.Marshal(plan)
	}
	return result, err
}

func configureTSPlugin(p map[string]any, web, exe, overrides string, excluded []string, node bool, db string) (bool, error) {
	cmd, _ := p["local"].([]any)
	if len(cmd) >= 3 && cmd[0] == "sf" && cmd[1] == "_plugin" {
		cmd[0] = filepath.ToSlash(exe)
		opts := pluginOptions(p["opt"])
		switch cmd[2] {
		case "typescript":
			for i, v := range opts {
				if v == "dir=.sf/templates" {
					opts[i] = "dir=" + filepath.ToSlash(overrides)
				}
			}
			if node {
				opts = append(opts, "server=true")
				for _, raw := range opts {
					for opt := range strings.SplitSeq(fmt.Sprint(raw), ",") {
						if strings.HasPrefix(opt, "db=") && opt != "db="+db {
							return false, fmt.Errorf("TypeScript plugin %s conflicts with project db %s", opt, db)
						}
					}
				}
				if serverDB(db) && !hasPluginOption(opts, "db") {
					opts = append(opts, "db="+db)
				}
			}
			p["opt"] = opts
			return true, nil
		case "template", "topology":
			if node && !hasPluginOption(opts, "default_language") {
				p["opt"] = append(opts, "default_language=typescript")
			}
		}
		return false, nil
	}
	name, _ := p["local"].(string)
	if len(cmd) > 0 {
		name, _ = cmd[0].(string)
	}
	remote, _, _ := strings.Cut(fmt.Sprint(p["remote"]), ":")
	if name == "node" && len(cmd) > 1 {
		name = filepath.Base(fmt.Sprint(cmd[1]))
		var bin string
		switch name {
		case "protoc-gen-es":
			bin = esPlugin
		case "protoc-gen-connect-query":
			bin = queryPlugin
		default:
			return false, nil
		}
		if !fileExists(filepath.Join(web, bin)) {
			return false, fmt.Errorf("missing %s in %s: install the plugin and update package-lock.json", bin, web)
		}
		cmd[1] = filepath.ToSlash(filepath.Join(web, bin))
	}
	if filepath.Base(name) != "protoc-gen-es" && filepath.Base(name) != "protoc-gen-connect-query" &&
		remote != "buf.build/bufbuild/es" && remote != "buf.build/connectrpc/query-es" {
		return false, nil
	}
	// Do not filter the input to sf itself. It needs internal descriptors
	// for checking deployment, resolving channel types and building workers.
	exclude, _ := p["exclude_types"].([]any)
	configured := exclude
	for _, name := range excluded {
		if !slices.Contains(configured, any(name)) {
			exclude = append(exclude, name)
		}
	}
	if len(exclude) > 0 {
		p["exclude_types"] = exclude
	}
	return true, nil
}

func generateTypeScript(root string, cfg *ProjectConfig, fds *descriptorpb.FileDescriptorSet, arch *archir.Architecture, env []string) error {
	web := filepath.Join(root, cfg.Web.Dir)
	if err := ensureWebDeps(web, cfg.Target == targetTypeScript, env); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	plan, err := tsGenerationPlan(root, web, exe, cfg.Codegen.TemplateDir, tsExcludedServices(fds, arch), cfg.Target == targetTypeScript, cfg.DB)
	if err != nil {
		return err
	}
	stage, err := os.MkdirTemp(filepath.Join(root, ".sf"), "ts-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	path := filepath.Join(stage, tsPlan)
	if err := os.WriteFile(path, plan.sdk, 0644); err != nil {
		return err
	}
	fmt.Printf("[%s] Building Protobuf-ES and Connect clients...\n", cfg.Name)
	if err := runCmd(root, env, "buf", "generate", "--template", path, "--output", stage); err != nil {
		return err
	}
	src := filepath.Join(stage, "gen")
	if !fileExists(filepath.Join(src, "sdk.ts")) {
		return fmt.Errorf("missing sdk.ts from sf _plugin typescript")
	}
	if len(plan.extra) > 0 {
		if err := os.WriteFile(path, plan.extra, 0644); err != nil {
			return err
		}
		if err := runCmd(root, env, "buf", "generate", "--template", path); err != nil {
			return err
		}
	}
	if cfg.Target == targetTypeScript {
		node := filepath.Join(src, "__sf_node")
		if err := installNodeServer(node, web); err != nil {
			return err
		}
		if err := os.RemoveAll(node); err != nil {
			return err
		}
	}
	if err := syncSDK(src, filepath.Join(web, "src", "gen")); err != nil {
		return err
	}
	return installRPCWeb(root, cfg, arch)
}

// Run only after codegen.custom so generated UI and server modules enter
// the very first build together with their imports.
func buildTypeScript(root string, cfg *ProjectConfig, env []string) error {
	web := filepath.Join(root, cfg.Web.Dir)
	if !fileExists(filepath.Join(web, "index.html")) {
		return runCmd(web, env, "node", "node_modules/typescript/bin/tsc", "--project", "tsconfig.json")
	}
	if err := runCmd(web, env, "npm", "run", "build"); err != nil {
		return err
	}
	if cfg.Target == targetFullStack {
		dist := filepath.Join(root, cfg.Web.DistDir)
		if !fileExists(filepath.Join(dist, "index.html")) {
			return fmt.Errorf("missing %s/index.html after web build", dist)
		}
		return embedWebDist(dist, root)
	}
	return nil
}

// Handler modules belong to the application after creation. The generated
// registry remains exhaustive, including after a service is added or removed.
func installNodeServer(src, web string) error {
	dst := filepath.Join(web, "server")
	if !fileExists(filepath.Join(src, "gen", "registry.ts")) {
		return fmt.Errorf("sf _plugin typescript did not generate the Node service registry")
	}
	if raw, err := os.ReadFile(filepath.Join(src, "warnings.txt")); err == nil {
		fmt.Print(string(raw))
	} else if !os.IsNotExist(err) {
		return err
	}
	if fileExists(filepath.Join(src, "gen", "cells.ts")) {
		if err := checkNodeCellDeps(src, web); err != nil {
			return err
		}
	}
	if err := syncSDK(filepath.Join(src, "gen"), filepath.Join(dst, "gen")); err != nil {
		return err
	}
	if !fileExists(filepath.Join(dst, "main.ts")) {
		if err := copyLayoutOnce("typescript/server", dst); err != nil {
			return err
		}
		if err := copyEmbeddedOnce("typescript/api-config.ts", filepath.Join(dst, "config.ts")); err != nil {
			return err
		}
	}
	for _, name := range []string{"handlers", "cells"} {
		if err := installNodeSources(filepath.Join(src, name), filepath.Join(dst, name)); err != nil {
			return err
		}
	}
	return installNodeSources(filepath.Join(src, "test"), filepath.Join(web, "test"))
}

// Existing projects own their manifests. Only request a migration when a
// generated worker actually imports a dependency absent from the project.
func checkNodeCellDeps(src, web string) error {
	var missing []string
	for _, dep := range []struct{ file, name, version string }{
		{"cell_runtime.ts", "p-queue", "10.0.0"},
		{"cells.ts", "@sindresorhus/fnv1a", "4.0.0"},
	} {
		body, err := os.ReadFile(filepath.Join(src, "gen", dep.file))
		if err != nil {
			return err
		}
		if bytes.Contains(body, []byte(dep.name)) && !fileExists(filepath.Join(web, "node_modules", dep.name, "package.json")) &&
			!fileExists(filepath.Join(web, "server", "node_modules", dep.name, "package.json")) {
			missing = append(missing, dep.name+"@"+dep.version)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing Node cell dependencies in %s: run npm install --save-exact %s there and regenerate", web, strings.Join(missing, " "))
	}
	return nil
}

func installNodeSources(src, dst string) error {
	if !dirExists(src) {
		return nil
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, 0755); err != nil {
		return err
	}
	for _, file := range entries {
		name := file.Name()
		out := filepath.Join(dst, name)
		if fileExists(out) {
			continue
		}
		body, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			return err
		}
		if err := os.WriteFile(out, body, 0644); err != nil {
			return err
		}
	}
	return nil
}

// protoc-gen-es preserves a file's leading copyright and license comments.
func generatedSDKFile(raw []byte) bool {
	for len(raw) > 0 {
		line, rest, _ := bytes.Cut(raw, []byte("\n"))
		line = bytes.TrimSpace(line)
		if bytes.HasPrefix(line, []byte("// @generated by protoc-gen-es ")) ||
			bytes.HasPrefix(line, []byte("// @generated by protoc-gen-connect-query ")) ||
			bytes.HasPrefix(line, []byte("// @generated by sf _plugin typescript.")) {
			return true
		}
		if len(line) > 0 && !bytes.HasPrefix(line, []byte("//")) {
			return false
		}
		raw = rest
	}
	return false
}

func syncSDK(src, dst string) error {
	// Only remove stale files owned by the configured generators. A failed plugin never
	// touches the last working SDK, and hand-authored files remain untouched.
	var stale []string
	if dirExists(dst) {
		err := filepath.WalkDir(dst, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("expected a regular file in generated output, found %s", path)
			}
			rel, err := filepath.Rel(dst, path)
			if err != nil {
				return err
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			owned := generatedSDKFile(raw)
			if fileExists(filepath.Join(src, rel)) {
				if !owned {
					return fmt.Errorf("refusing to replace handwritten file %s", path)
				}
			} else if owned {
				stale = append(stale, path)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	if err := copyDirRecursive(src, dst); err != nil {
		return err
	}
	for _, path := range stale {
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	return nil
}
