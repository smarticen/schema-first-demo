package codegen

import (
	"slices"
	"testing"

	"schema-first-demo/templates"
)

func TestPresetCatalog(t *testing.T) {
	catalog := Presets()
	var names []string
	for _, p := range catalog {
		names = append(names, p.Name)
		if p.Description == "" || ValidateCustomPath(p.Output) != nil {
			t.Errorf("invalid preset metadata: %+v", p)
		}
		if _, err := templates.ReadCodegen(presetCatalog[p.Name].template); err != nil {
			t.Errorf("%s: %v", p.Name, err)
		}
	}
	want := []string{"agent-skill", "embeddinggemma2", "go-effects", "go-fsm", "mcp", "mcp-read-client", "react-actions", "sqlc-adapters"}
	if !slices.Equal(names, want) {
		t.Fatalf("preset names = %v, want %v", names, want)
	}
	catalog[0] = PresetInfo{}
	if Presets()[0].Name != want[0] {
		t.Fatal("mutating a snapshot changed the catalog")
	}
}

func TestPresetRequirements(t *testing.T) {
	standalone := DescriptorPresetNames()
	for _, p := range Presets() {
		t.Run(p.Name, func(t *testing.T) {
			if p.RequiresSQLC != (p.Name == "sqlc-adapters") || p.ProjectOnly != p.RequiresSQLC ||
				p.RequiresData != (p.Name == "react-actions" || p.Name == "sqlc-adapters") {
				t.Fatalf("unexpected preset requirements: %+v", p)
			}
			if slices.Contains(standalone, p.Name) == p.ProjectOnly {
				t.Fatal("plugin availability does not match the catalog")
			}
			for _, data := range []string{"", "inputs.yaml"} {
				dataOK := (data != "") == p.RequiresData
				err := ValidateDescriptorPreset(p.Name, data != "")
				if (err == nil) != (dataOK && !p.ProjectOnly) {
					t.Errorf("descriptor data %q: %v", data, err)
				}
				for _, sqlc := range []bool{false, true} {
					ct := CustomTemplate{Preset: p.Name, Out: "gen/adapters", Data: data, SQLC: sqlc}
					if err := ValidateCustomTemplate(ct); (err == nil) != (dataOK && sqlc == p.RequiresSQLC) {
						t.Errorf("project data %q sqlc %t: %v", data, sqlc, err)
					}
				}
			}
			if p.ProjectOnly {
				if _, _, err := RenderPreset(p.Name, &ProjectModel{}); err == nil {
					t.Fatal("standalone rendering accepted a project-only preset")
				}
			}
		})
	}
	if err := ValidateCustomTemplate(CustomTemplate{Preset: "unknown", Out: "gen/tools"}); err == nil {
		t.Fatal("unknown preset passed preflight")
	}
}
