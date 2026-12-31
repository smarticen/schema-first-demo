// Package scaffold handles application-owned layouts, inputs and text templates.
package scaffold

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

// ValidatePath requires a slash-separated relative path inside the project.
func ValidatePath(rel string) error {
	if rel == "" || rel == "." || !fs.ValidPath(rel) || strings.ContainsAny(rel, "\\:\x00\r\n") || !filepath.IsLocal(rel) {
		return fmt.Errorf("invalid relative path %q", rel)
	}
	return nil
}

// LoadData reads a declarative YAML/JSON data file inside baseDir and optionally validates it
// against a JSON Schema file. No arbitrary code is executed.
func LoadData(baseDir, dataPath, schemaPath string) (any, error) {
	raw, err := readContainedFile(baseDir, dataPath)
	if err != nil {
		return nil, fmt.Errorf("read template data %s: %w", dataPath, err)
	}
	data, err := DecodeData(raw)
	if err != nil {
		return nil, fmt.Errorf("decode template data %s: %w", dataPath, err)
	}
	if schemaPath != "" {
		schemaRaw, err := readContainedFile(baseDir, schemaPath)
		if err != nil {
			return nil, fmt.Errorf("read template data schema %s: %w", schemaPath, err)
		}
		if err := ValidateSchema(schemaPath, schemaRaw, data); err != nil {
			return nil, fmt.Errorf("validate template data %s against %s: %w", dataPath, schemaPath, err)
		}
	}
	return data, nil
}

func readContainedFile(baseDir, rel string) ([]byte, error) {
	if baseDir == "" {
		baseDir = "."
	}
	if err := ValidatePath(rel); err != nil {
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

func DecodeData(raw []byte) (any, error) {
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

func ValidateSchema(name string, schemaRaw []byte, data any) error {
	schemaDoc, err := DecodeData(schemaRaw)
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
