package codegen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

// ValidateCustomPath checks that a relative path declared in sf.yaml or plugin
// options stays within the project tree and uses slash-separated segments.
func ValidateCustomPath(rel string) error {
	if rel == "" || rel == "." || !fs.ValidPath(rel) || strings.ContainsAny(rel, "\\:\x00\r\n") || !filepath.IsLocal(rel) {
		return fmt.Errorf("invalid relative path %q", rel)
	}
	return nil
}

// SQLC writes the Go package and, for dual-dialect builds, the JSON models
// consumed by BindDialect. Compare whole path components on every host.
func sqlcOwnsOutput(rel string) bool {
	rel = strings.ToLower(filepath.ToSlash(rel))
	for _, dir := range []string{"internal/queries", "internal/data/sql/metadata/sqlite", "internal/data/sql/metadata/postgres"} {
		if rel == dir || strings.HasPrefix(rel, dir+"/") {
			return true
		}
	}
	return false
}

// ValidateCustomTemplates checks the complete set before rendering anything.
// Each built-in preset owns one fixed file per output directory, regardless
// of the input data. Distinct presets can share a directory.
func ValidateCustomTemplates(entries []CustomTemplate) error {
	owners := make(map[string]string)
	for _, ct := range entries {
		if err := ValidateCustomTemplate(ct); err != nil {
			return err
		}
		if ct.Preset == "" {
			continue
		}
		key := path.Join(ct.Out, presetCatalog[ct.Preset].output)
		if first, exists := owners[key]; exists {
			return fmt.Errorf("custom templates %q and %q both write preset %q in %q: combine their inputs or choose separate outputs", first, ct.Name, ct.Preset, ct.Out)
		}
		owners[key] = ct.Name
	}
	return nil
}

// ValidateCustomTemplate checks a single codegen.custom entry before staging or rendering.
func ValidateCustomTemplate(ct CustomTemplate) error {
	if err := ValidateCustomPath(ct.Out); err != nil {
		return fmt.Errorf("custom template %q out: %w", ct.Name, err)
	}
	if ct.TemplateDir != "" && ct.Preset != "" {
		return fmt.Errorf("custom template %q accepts either template_dir or preset, not both", ct.Name)
	}
	if ct.Preset != "" {
		p, err := lookupPreset(ct.Preset, true)
		if err != nil {
			return fmt.Errorf("custom template %q: %w", ct.Name, err)
		}
		if p.requiresSQLC && !ct.SQLC {
			return fmt.Errorf("custom template %q: %s requires sqlc: true", ct.Name, ct.Preset)
		}
		if ct.SQLC && !p.requiresSQLC {
			return fmt.Errorf("custom template %q: %s does not accept sqlc: true", ct.Name, ct.Preset)
		}
		if err := p.validateData(ct.Preset, ct.Data != ""); err != nil {
			return fmt.Errorf("custom template %q: %w", ct.Name, err)
		}
	}
	if ct.SQLC && sqlcOwnsOutput(ct.Out) {
		return fmt.Errorf("custom template %q sqlc requires a template directory and a separate output", ct.Name)
	}
	if ct.TemplateDir == "" && ct.Preset == "" {
		return fmt.Errorf("custom template %q requires template_dir or preset", ct.Name)
	}
	if ct.TemplateDir != "" {
		if err := ValidateCustomPath(ct.TemplateDir); err != nil {
			return fmt.Errorf("custom template %q template_dir: %w", ct.Name, err)
		}
	}
	if ct.Data != "" {
		if err := ValidateCustomPath(ct.Data); err != nil {
			return fmt.Errorf("custom template %q data: %w", ct.Name, err)
		}
	}
	if ct.DataSchema != "" {
		if ct.Data == "" {
			return fmt.Errorf("custom template %q data_schema requires data", ct.Name)
		}
		if err := ValidateCustomPath(ct.DataSchema); err != nil {
			return fmt.Errorf("custom template %q data_schema: %w", ct.Name, err)
		}
	}
	return nil
}

// LoadCustomData reads a declarative YAML/JSON data file inside baseDir (or directly
// when baseDir is empty for standalone protoc plugins) and optionally validates it
// against a JSON Schema file. No arbitrary code is executed.
func LoadCustomData(baseDir, dataPath, schemaPath string) (any, error) {
	raw, err := readContainedFile(baseDir, dataPath)
	if err != nil {
		return nil, fmt.Errorf("read template data %s: %w", dataPath, err)
	}
	data, err := decodeStructuredData(raw)
	if err != nil {
		return nil, fmt.Errorf("decode template data %s: %w", dataPath, err)
	}
	if schemaPath != "" {
		schemaRaw, err := readContainedFile(baseDir, schemaPath)
		if err != nil {
			return nil, fmt.Errorf("read template data schema %s: %w", schemaPath, err)
		}
		if err := validateAgainstJSONSchema(schemaPath, schemaRaw, data); err != nil {
			return nil, fmt.Errorf("validate template data %s against %s: %w", dataPath, schemaPath, err)
		}
	}
	return data, nil
}

func readContainedFile(baseDir, rel string) ([]byte, error) {
	if baseDir == "" {
		return os.ReadFile(filepath.FromSlash(rel))
	}
	if err := ValidateCustomPath(rel); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(baseDir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	info, err := root.Lstat(filepath.FromSlash(rel))
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("expected regular file at %s", rel)
	}
	return root.ReadFile(filepath.FromSlash(rel))
}

func decodeStructuredData(raw []byte) (any, error) {
	var parsed any
	if err := yaml.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	normalized, err := normalizeDataValue(parsed)
	if err != nil {
		return nil, err
	}
	// Round-trip through JSON to guarantee standard jsonschema-compatible types
	// (map[string]any, []any, string, bool, json.Number/float64, nil).
	encoded, err := json.Marshal(normalized)
	if err != nil {
		return nil, err
	}
	var out any
	dec := json.NewDecoder(bytes.NewReader(encoded))
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func normalizeDataValue(v any) (any, error) {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			nv, err := normalizeDataValue(val)
			if err != nil {
				return nil, err
			}
			out[k] = nv
		}
		return out, nil
	case map[any]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			ks, ok := k.(string)
			if !ok {
				return nil, fmt.Errorf("map key %v must be a string", k)
			}
			nv, err := normalizeDataValue(val)
			if err != nil {
				return nil, err
			}
			out[ks] = nv
		}
		return out, nil
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			nv, err := normalizeDataValue(val)
			if err != nil {
				return nil, err
			}
			out[i] = nv
		}
		return out, nil
	default:
		return v, nil
	}
}

func schemaResourceURL(name string) string {
	u := &url.URL{
		Scheme: "sf",
		Host:   "template-data",
		Path:   path.Clean("/" + strings.ReplaceAll(name, "\\", "/")),
	}
	return u.String()
}

func validateAgainstJSONSchema(name string, schemaRaw []byte, data any) error {
	schemaDoc, err := decodeStructuredData(schemaRaw)
	if err != nil {
		return fmt.Errorf("parse schema: %w", err)
	}
	compiler := jsonschema.NewCompiler()
	compiler.UseLoader(nil)
	resource := schemaResourceURL(name)
	if err := compiler.AddResource(resource, schemaDoc); err != nil {
		return fmt.Errorf("load schema: %w", err)
	}
	schema, err := compiler.Compile(resource)
	if err != nil {
		return fmt.Errorf("compile schema: %w", err)
	}
	return schema.Validate(data)
}
