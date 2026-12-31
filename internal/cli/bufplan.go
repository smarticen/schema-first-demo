package cli

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"schema-first-demo/internal/backend"
	"schema-first-demo/internal/codegen"

	"go.yaml.in/yaml/v3"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Keep the protoc-gen-go M options in their original order. protogen owns
// import-path and package-name precedence, including repeated options.
type goBufPlan struct {
	config   map[string]any
	mappings []string
}

func goPluginName(plugin map[string]any) string {
	name, _ := plugin["local"].(string)
	if cmd, ok := plugin["local"].([]any); ok && len(cmd) != 0 {
		name, _ = cmd[0].(string)
	}
	if name != "" {
		return strings.TrimSuffix(filepath.Base(name), ".exe")
	}
	remote, _, _ := strings.Cut(fmt.Sprint(plugin["remote"]), ":")
	switch remote {
	case "buf.build/protocolbuffers/go":
		return "protoc-gen-go"
	case "buf.build/grpc/go":
		return "protoc-gen-go-grpc"
	case "buf.build/connectrpc/go":
		return "protoc-gen-connect-go"
	}
	return ""
}

func readGoBufPlan(root, target string) (goBufPlan, error) {
	var plan goBufPlan
	if !backend.Lookup(target).GoModule() {
		return plan, nil
	}
	file := filepath.Join(root, "buf.gen.yaml")
	raw, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		// Lint can run before the project skeleton is installed.
		return plan, nil
	}
	if err != nil {
		return plan, fmt.Errorf("read %s: %w", file, err)
	}
	if err := yaml.Unmarshal(raw, &plan.config); err != nil {
		return plan, fmt.Errorf("parse %s: %w", file, err)
	}
	plugins, _ := plan.config["plugins"].([]any)
	if len(plugins) == 0 {
		return plan, fmt.Errorf("%s has no plugins", file)
	}
	for _, item := range plugins {
		plugin, ok := item.(map[string]any)
		if !ok {
			return plan, fmt.Errorf("%s has an invalid plugin", file)
		}
		if goPluginName(plugin) != "protoc-gen-go" {
			continue
		}
		for _, option := range pluginOptions(plugin["opt"]) {
			for arg := range strings.SplitSeq(fmt.Sprint(option), ",") {
				if strings.HasPrefix(arg, "M") && strings.Contains(arg, "=") {
					plan.mappings = append(plan.mappings, arg)
				}
			}
		}
	}
	return plan, nil
}

// Only the standard generators inherit the application's Go mappings.
// Explicit per-plugin options and unrelated generators are left intact.
func (plan goBufPlan) render(root, exe, module, templateDir string, fds *descriptorpb.FileDescriptorSet) ([]byte, error) {
	if plan.config == nil {
		var err error
		if plan, err = readGoBufPlan(root, targetGo); err != nil {
			return nil, err
		}
		if plan.config == nil {
			return nil, fmt.Errorf("missing %s", filepath.Join(root, "buf.gen.yaml"))
		}
	}
	opts := codegen.Options{GoModule: module, IncludeFile: apiInputs(root), GoMappings: plan.mappings}
	_, mappings := opts.DescriptorInputs(fds)
	for _, item := range plan.config["plugins"].([]any) {
		plugin := item.(map[string]any)
		name := goPluginName(plugin)
		policy := name == "protoc-gen-sf-policy"
		if cmd, ok := plugin["local"].([]any); ok && len(cmd) >= 3 && cmd[0] == "sf" && cmd[1] == "_plugin" {
			policy = cmd[2] == "policy"
			cmd[0] = exe
		}
		if policy && templateDir != "" {
			opts := pluginOptions(plugin["opt"])
			if !hasPluginOption(opts, "dir") {
				plugin["opt"] = append(opts, "dir="+templateDir)
			}
		}
		if len(mappings) == 0 {
			continue
		}
		switch name {
		case "sf", "protoc-gen-sf-policy", "protoc-gen-go", "protoc-gen-go-grpc", "protoc-gen-go-http", "protoc-gen-go-errors", "protoc-gen-openapi", "protoc-gen-connect-go":
			opts := pluginOptions(plugin["opt"])
			explicit := opts
			for _, mapping := range mappings {
				prefix, _, _ := strings.Cut(mapping, "=")
				if !hasPluginOption(explicit, prefix) {
					opts = append(opts, mapping)
				}
			}
			plugin["opt"] = opts
		}
	}
	return yaml.Marshal(plan.config)
}

func pluginOptions(value any) []any {
	switch v := value.(type) {
	case string:
		return []any{v}
	case []any:
		return v
	default:
		return nil
	}
}

func hasPluginOption(opts []any, name string) bool {
	for _, opt := range opts {
		for item := range strings.SplitSeq(fmt.Sprint(opt), ",") {
			if strings.HasPrefix(item, name+"=") {
				return true
			}
		}
	}
	return false
}

func isDefaultTopology(p map[string]any) bool {
	cmd, _ := p["local"].([]any)
	return len(cmd) == 3 && cmd[0] == "sf" && cmd[1] == "_plugin" && cmd[2] == "topology" &&
		p["out"] == "." && p["strategy"] == "all" && len(p) == 3
}

func (plan goBufPlan) hasDefaultTopology() bool {
	plugins, _ := plan.config["plugins"].([]any)
	for _, raw := range plugins {
		if p, ok := raw.(map[string]any); ok && isDefaultTopology(p) {
			return true
		}
	}
	return false
}

// In a source-relative plan, local inputs are always written under api/.
// A contract shared with another Go module may name a different import path.
// Supply standard protoc M mappings to all consumers, without editing the
// source, overriding user mappings, or redirecting imported dependencies.
func appGoBufPlan(root string, cfg *ProjectConfig, fds *descriptorpb.FileDescriptorSet) (goBufPlan, error) {
	plan, err := readGoBufPlan(root, cfg.Target)
	if err != nil || !cfg.plan().GoModule() {
		return plan, err
	}
	plugins, _ := plan.config["plugins"].([]any)
	for _, item := range plugins {
		p := item.(map[string]any)
		if goPluginName(p) != "protoc-gen-go" || p["out"] != "api" {
			continue
		}
		opts := pluginOptions(p["opt"])
		relative := false
		for _, opt := range opts {
			for arg := range strings.SplitSeq(fmt.Sprint(opt), ",") {
				if strings.HasPrefix(arg, "paths=") {
					relative = arg == "paths=source_relative"
				}
			}
		}
		if !relative {
			continue
		}
		include := apiInputs(root)
		for _, file := range fds.GetFile() {
			name := file.GetName()
			pkg, alias, _ := strings.Cut(file.GetOptions().GetGoPackage(), ";")
			if pkg == "" || !include(name) || hasPluginOption(opts, "M"+name) {
				continue
			}
			dest := path.Join(cfg.GoModule, "api", path.Dir(name))
			if dest == pkg {
				continue
			}
			mapping := "M" + name + "=" + dest
			if alias != "" {
				mapping += ";" + alias
			}
			plan.mappings = append(plan.mappings, mapping)
		}
		break
	}
	return plan, nil
}

// Run the application's own Buf plan once, including for fullstack projects.
// Local plugins and explicit inputs are relative to the model. Only their
// outputs belong to the generated project, which can be a temporary workspace.
func generateAppPlugins(source, output string, env []string, fds *descriptorpb.FileDescriptorSet) error {
	const plan = "buf.gen.custom.yaml"
	raw, err := os.ReadFile(filepath.Join(source, plan))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var cfg struct {
		Inputs []yaml.Node `yaml:"inputs"`
		Clean  bool        `yaml:"clean"`
	}
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return fmt.Errorf("%s: %w", plan, err)
	}
	if cfg.Clean {
		return fmt.Errorf("%s: clean would delete directories shared with application sources, remove clean or run buf generate separately", plan)
	}
	args := []string{"generate", "--template", plan, "--output", output}
	if len(cfg.Inputs) == 0 {
		// FileDescriptorSet loses Buf's import marker. Select the same roots as
		// the built-in plugins, leaving dependencies available for resolution.
		args = append(args, filepath.Join(output, apiDescriptorFile))
		include := apiInputs(output)
		for _, file := range fds.GetFile() {
			if include(file.GetName()) {
				args = append(args, "--path", file.GetName())
			}
		}
	}
	return runCmd(source, env, "buf", args...)
}
