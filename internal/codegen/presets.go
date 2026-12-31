package codegen

import (
	"fmt"
	"go/format"
	"maps"
	"slices"
	"strings"
)

// PresetInfo describes a built-in template and its generation requirements.
// ProjectOnly entries require the application build, outside standalone protoc.
type PresetInfo struct {
	Name         string `json:"name"`
	Output       string `json:"output"`
	Description  string `json:"description"`
	RequiresData bool   `json:"requires_data"`
	RequiresSQLC bool   `json:"requires_sqlc"`
	ProjectOnly  bool   `json:"project_only"`
}

type presetSpec struct {
	template, output, description string
	schema                        string
	requiresData, requiresSQLC    bool
	input                         func(CustomTemplate, *ProjectModel) (any, error)
}

func (p presetSpec) projectOnly() bool { return p.requiresSQLC }

// The catalog is fixed at build time. Neither project data nor plugins can
// register executable hooks.
var presetCatalog = map[string]presetSpec{
	"agent-skill": {
		template: "docs/agent_skill.md.tmpl", output: "SKILL.md",
		description: "Markdown skill for public RPC tools",
	},
	"embeddinggemma2": {
		template: "models/embeddinggemma2.yml.tmpl", output: "Taskfile.yml",
		description: "Task commands to install and serve EmbeddingGemma 2 with LiteRT-LM",
	},
	"go-effects": {
		template: "go/arch_effects.go.tmpl", output: "effects_gen.go",
		description: "Typed function and gRPC bindings with optional static query compositions for existing Go applications",
		input:       standaloneEffects,
	},
	"go-fsm": {
		template: "go/arch_behavior.go.tmpl", output: "fsm_gen.go",
		description: "Stateless transition functions for existing Go applications",
		input:       standaloneBehavior,
	},
	"mcp": {
		template: "go/mcp_tools.go.tmpl", output: "mcp_tools_gen.go",
		description: "Go catalog of MCP tool metadata",
	},
	"mcp-read-client": {
		template: "go/mcp_read_client.go.tmpl", output: "mcp_read_client_gen.go",
		description: "Connect-Go client for scoped read-only MCP tools",
	},
	ReactActionsPreset: {
		template: "web/react_actions.tsx.tmpl", output: "actions.tsx",
		description:  "React buttons and Radix menus with optional RPC access checks",
		requiresData: true, schema: reactActionsSchema,
	},
	sqlcPreset: {
		template: "go/sqlc_adapters.go.tmpl", output: "sqlc_adapters_gen.go",
		description:  "Go adapters for scoped sqlc queries and RPC response projections",
		requiresData: true, requiresSQLC: true, input: sqlcAdapterInput,
	},
}

// Presets returns an independent snapshot sorted by name.
func Presets() []PresetInfo {
	out := make([]PresetInfo, 0, len(presetCatalog))
	for _, name := range slices.Sorted(maps.Keys(presetCatalog)) {
		p := presetCatalog[name]
		out = append(out, PresetInfo{
			Name: name, Output: p.output, Description: p.description,
			RequiresData: p.requiresData, RequiresSQLC: p.requiresSQLC, ProjectOnly: p.projectOnly(),
		})
	}
	return out
}

// DescriptorPresetNames lists only presets available to the template plugin.
func DescriptorPresetNames() []string {
	var names []string
	for _, p := range Presets() {
		if !p.ProjectOnly {
			names = append(names, p.Name)
		}
	}
	return names
}

func lookupPreset(name string, project bool) (presetSpec, error) {
	p, ok := presetCatalog[name]
	if !ok {
		names := DescriptorPresetNames()
		if project {
			names = slices.Sorted(maps.Keys(presetCatalog))
		}
		return p, fmt.Errorf("unknown template preset %q (supported: %s)", name, strings.Join(names, ", "))
	}
	if !project && p.projectOnly() {
		return p, fmt.Errorf("template preset %q requires project generation", name)
	}
	return p, nil
}

func (p presetSpec) validateData(name string, hasData bool) error {
	if p.requiresData && !hasData {
		return fmt.Errorf("%s requires data", name)
	}
	if !p.requiresData && hasData {
		return fmt.Errorf("cannot combine preset with data")
	}
	return nil
}

// ValidateDescriptorPreset checks the plugin options before opening data files.
func ValidateDescriptorPreset(name string, hasData bool) error {
	p, err := lookupPreset(name, false)
	if err != nil {
		return err
	}
	return p.validateData(name, hasData)
}

// RenderPreset renders a standalone descriptor preset.
func RenderPreset(name string, model *ProjectModel) (string, []byte, error) {
	p, err := lookupPreset(name, false)
	if err != nil {
		return "", nil, err
	}
	return p.render("", CustomTemplate{Preset: name}, model)
}

func renderProjectPreset(overrideDir string, ct CustomTemplate, model *ProjectModel) (string, []byte, error) {
	p, err := lookupPreset(ct.Preset, true)
	if err != nil {
		return "", nil, err
	}
	return p.render(overrideDir, ct, model)
}

func (p presetSpec) render(overrideDir string, ct CustomTemplate, model *ProjectModel) (string, []byte, error) {
	if p.schema != "" {
		if err := validateAgainstJSONSchema(ct.Preset+".yaml", []byte(p.schema), model.Data); err != nil {
			return "", nil, fmt.Errorf("%s: %w", ct.Preset, err)
		}
	}
	var input any = model
	if p.input != nil {
		var err error
		input, err = p.input(ct, model)
		if err != nil {
			return "", nil, err
		}
	}
	body, err := RenderTemplate(overrideDir, p.template, input)
	if err != nil {
		return "", nil, err
	}
	if strings.HasSuffix(p.output, ".go") {
		body, err = format.Source(body)
		if err != nil {
			return "", nil, fmt.Errorf("format %s: %w", p.output, err)
		}
	}
	return p.output, body, nil
}
