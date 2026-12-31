package codegen

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCustomPresetOutputOwnership(t *testing.T) {
	root := t.TempDir()
	entries := []CustomTemplate{
		{Name: "scopes", Preset: sqlcPreset, SQLC: true, Data: "scopes.yaml", Out: "gen/library"},
		{Name: "projections", Preset: sqlcPreset, SQLC: true, Data: "rows.yaml", Out: "gen/library"},
	}
	// Report the conflict before loading files, running sqlc or writing output.
	err := new(ProjectModel).RenderCustom(root, "", entries)
	for _, want := range []string{"scopes", "projections", "gen/library", sqlcPreset} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("missing %s in %v", want, err)
		}
	}
	entries[1].Out = "gen/lists"
	entries = append(entries,
		CustomTemplate{Preset: "embeddinggemma2", Out: "gen/library"},
		CustomTemplate{Preset: "agent-skill", Out: "gen/library"})
	if err := ValidateCustomTemplates(entries); err != nil {
		t.Fatal(err)
	}
}

func TestCustomTemplateDataSchemaPartialsAndDescriptorContext(t *testing.T) {
	root := t.TempDir()
	fds := syntheticArticleFDS()

	// Declare portable data + JSON Schema for an unrelated publishing/article domain.
	if err := os.MkdirAll(filepath.Join(root, "schema", "specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	specYAML := `
domain: publishing
statuses:
  - code: draft
    label: Draft
  - code: published
    label: Published
`
	schemaJSON := `{
  "type": "object",
  "required": ["domain", "statuses"],
  "additionalProperties": false,
  "properties": {
    "domain": { "type": "string", "minLength": 1 },
    "statuses": {
      "type": "array",
      "minItems": 1,
      "items": {
        "type": "object",
        "required": ["code", "label"],
        "additionalProperties": false,
        "properties": {
          "code": { "type": "string", "minLength": 1 },
          "label": { "type": "string", "minLength": 1 }
        }
      }
    }
  }
}`
	if err := os.WriteFile(filepath.Join(root, "schema", "specs", "rules.yaml"), []byte(specYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "schema", "specs", "rules.schema.json"), []byte(schemaJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	tmplDir := filepath.Join(root, "schema", "templates", "rules")
	if err := os.MkdirAll(tmplDir, 0o755); err != nil {
		t.Fatal(err)
	}
	partial := `{{define "header"}}// Code generated for {{.Data.domain}}. DO NOT EDIT.{{end}}`
	goTmpl := `{{template "header" .}}
package rules

var StatusLabels = map[string]string{
{{- range .Data.statuses}}
	{{quote .code}}: {{quote .label}},
{{- end}}
}

var ServiceNames = []string{
{{- range .Services}}
	{{quote .FullName}},
{{- end}}
}

var InputGoNames = map[string]string{
{{- range $svc := .Services}}
{{- range $m := $svc.Methods}}
{{- range $m.InputFields}}
	{{quote (printf "%s.%s.%s" $svc.GoName $m.GoName .ProtoName)}}: {{quote .GoName}},
{{- end}}
{{- end}}
{{- end}}
}
`
	if err := os.WriteFile(filepath.Join(tmplDir, "common.partial"), []byte(partial), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmplDir, "rules_gen.go.tmpl"), []byte(goTmpl), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := Options{
		GoModule: "example.com/demo",
		DB:       "sqlite",
		Custom: []CustomTemplate{
			{
				Name:        "domain-rules",
				TemplateDir: "schema/templates/rules",
				Data:        "schema/specs/rules.yaml",
				DataSchema:  "schema/specs/rules.schema.json",
				Out:         "gen/rules",
			},
		},
	}
	if err := Generate(root, opts, fds); err != nil {
		t.Fatalf("Generate failed: %v", err)
	}

	// Partial file must not be emitted.
	for _, unexpected := range []string{"common.partial", "common"} {
		if _, err := os.Stat(filepath.Join(root, "gen", "rules", unexpected)); !os.IsNotExist(err) {
			t.Fatalf("partial template should not emit %s", unexpected)
		}
	}
	outBytes, err := os.ReadFile(filepath.Join(root, "gen", "rules", "rules_gen.go"))
	if err != nil {
		t.Fatalf("read generated rules_gen.go: %v", err)
	}
	got := string(outBytes)
	for _, want := range []string{
		"// Code generated for publishing. DO NOT EDIT.",
		`"draft":`, `"Draft"`,
		`"published":`, `"Published"`,
		`"article.v1.ArticleService"`,
		`"ArticleService.ListArticles.page_size":`, `"PageSize"`,
		`"ArticleService.UpdateArticle.update_mask":`, `"UpdateMask"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("rules_gen.go missing %q:\n%s", want, got)
		}
	}
}

func TestCustomTemplateDataScopedToEntry(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "tmpl"), 0755); err != nil {
		t.Fatal(err)
	}
	for path, body := range map[string]string{
		"labels.json":               `{"label":"Invoice"}`,
		"tmpl/__service__.txt.tmpl": `{{.Service.Slug}}:{{with .Project.Data}}{{.label}}{{else}}default{{end}}`,
	} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	model := &ProjectModel{Services: []*ServiceModel{{Slug: "billing"}}}
	if err := model.RenderCustom(root, "", []CustomTemplate{
		{TemplateDir: "tmpl", Data: "labels.json", Out: "custom"},
		{TemplateDir: "tmpl", Out: "plain"},
	}); err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string]string{"custom": "billing:Invoice", "plain": "billing:default"} {
		got, err := os.ReadFile(filepath.Join(root, dir, "billing.txt"))
		if err != nil || string(got) != want {
			t.Fatalf("%s: got %q, %v, want %q", dir, got, err, want)
		}
	}
}

func TestCustomTemplateDataValidationRejections(t *testing.T) {
	root := t.TempDir()
	fds := syntheticArticleFDS()
	if err := os.MkdirAll(filepath.Join(root, "schema", "specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "schema", "tmpl"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "schema", "tmpl", "out.txt.tmpl"), []byte("{{.Data.domain}}"), 0o644); err != nil {
		t.Fatal(err)
	}
	schemaJSON := `{"type":"object","required":["domain"],"additionalProperties":false,"properties":{"domain":{"type":"string","minLength":1}}}`
	if err := os.WriteFile(filepath.Join(root, "schema", "specs", "s.json"), []byte(schemaJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "schema", "specs", "bad.yaml"), []byte("unknown_field: 123\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		ct   CustomTemplate
		want string
	}{
		{
			name: "schema violation",
			ct: CustomTemplate{
				Name: "bad-data", TemplateDir: "schema/tmpl", Out: "gen/out",
				Data: "schema/specs/bad.yaml", DataSchema: "schema/specs/s.json",
			},
			want: "validate template data",
		},
		{
			name: "path traversal in data",
			ct: CustomTemplate{
				Name: "escape", TemplateDir: "schema/tmpl", Out: "gen/out",
				Data: "../outside.yaml",
			},
			want: "invalid relative path",
		},
		{
			name: "data_schema without data",
			ct: CustomTemplate{
				Name: "orphan-schema", TemplateDir: "schema/tmpl", Out: "gen/out",
				DataSchema: "schema/specs/s.json",
			},
			want: "data_schema requires data",
		},
		{
			name: "preset combined with data",
			ct: CustomTemplate{
				Name: "preset-data", Preset: "mcp", Out: "gen/out",
				Data: "schema/specs/bad.yaml",
			},
			want: "cannot combine preset with data",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := Generate(root, Options{GoModule: "example.com/demo", DB: "sqlite", Custom: []CustomTemplate{tc.ct}}, fds)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestCustomTemplateFailCrossCheck(t *testing.T) {
	root := t.TempDir()
	fds := syntheticArticleFDS()
	tmplDir := filepath.Join(root, "tmpl")
	if err := os.MkdirAll(tmplDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmplDir, "check.txt.tmpl"), []byte(`{{range .Services}}{{if eq .FullName "article.v1.ArticleService"}}{{fail (printf "unexpected service %s" .FullName)}}{{end}}{{end}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	err := Generate(root, Options{
		GoModule: "example.com/demo",
		DB:       "sqlite",
		Custom:   []CustomTemplate{{Name: "check", TemplateDir: "tmpl", Out: "gen/check"}},
	}, fds)
	if err == nil || !strings.Contains(err.Error(), "unexpected service article.v1.ArticleService") {
		t.Fatalf("expected cross-check failure, got %v", err)
	}
}

func TestValidateAgainstJSONSchemaSpecialPathsAndLocalRefs(t *testing.T) {
	schemaRaw := []byte(`{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "type": "object",
  "required": ["domain", "status"],
  "additionalProperties": false,
  "$defs": {
    "nonEmpty": {
      "$anchor": "nonEmptyText",
      "type": "string",
      "minLength": 1
    },
    "statusObj": {
      "type": "object",
      "required": ["code"],
      "additionalProperties": false,
      "properties": {
        "code": { "$ref": "#nonEmptyText" }
      }
    }
  },
  "properties": {
    "domain": { "$ref": "#/$defs/nonEmpty" },
    "status": { "$ref": "#/$defs/statusObj" }
  }
}`)
	validData := map[string]any{
		"domain": "billing",
		"status": map[string]any{"code": "open"},
	}
	invalidData := map[string]any{
		"domain": "billing",
		"status": map[string]any{"code": ""},
	}

	cases := []struct {
		name           string
		schemaPath     string
		wantLocSubstrs []string
	}{
		{
			name:           "windows temp path with hash and space",
			schemaPath:     `C:\Users\runner\AppData\Local\Temp\TestSchema#01\dir #2\rules.schema.json`,
			wantLocSubstrs: []string{"TestSchema%2301", "rules.schema.json"},
		},
		{
			name:           "relative path with hash space percent query and brackets",
			schemaPath:     `schema/dir #1/my rules 100%? [v1].schema.json`,
			wantLocSubstrs: []string{"dir%20%231", "my%20rules%20100%25%3F%20%5Bv1%5D.schema.json"},
		},
		{
			name:           "uncleaned relative path with hash and space",
			schemaPath:     `./specs/../dir #1/my schema.json`,
			wantLocSubstrs: []string{"dir%20%231", "my%20schema.json"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateAgainstJSONSchema(tc.schemaPath, schemaRaw, validData); err != nil {
				t.Fatalf("expected valid data to pass for %q, got %v", tc.schemaPath, err)
			}
			err := validateAgainstJSONSchema(tc.schemaPath, schemaRaw, invalidData)
			if err == nil {
				t.Fatalf("expected invalid data to fail for %q", tc.schemaPath)
			}
			msg := err.Error()
			if strings.Contains(msg, "anchor") {
				t.Fatalf("unexpected anchor error for %q: %v", tc.schemaPath, err)
			}
			for _, want := range tc.wantLocSubstrs {
				if !strings.Contains(msg, want) {
					t.Errorf("validation error for %q missing location %q:\n%s", tc.schemaPath, want, msg)
				}
			}
		})
	}
}

func TestLoadCustomDataWithSpecialPathCharacters(t *testing.T) {
	root := t.TempDir()
	relDir := filepath.Join("specs", "dir #1", "sub space")
	if err := os.MkdirAll(filepath.Join(root, relDir), 0o755); err != nil {
		t.Fatal(err)
	}
	schemaRel := "specs/dir #1/sub space/rules #1.schema.json"
	goodRel := "specs/dir #1/sub space/good #1.yaml"
	badRel := "specs/dir #1/sub space/bad #1.yaml"

	schemaJSON := `{
  "$defs": { "tag": { "type": "string", "minLength": 1 } },
  "type": "object",
  "required": ["tag"],
  "properties": { "tag": { "$ref": "#/$defs/tag" } }
}`
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(schemaRel)), []byte(schemaJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(goodRel)), []byte("tag: ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(badRel)), []byte("tag: 123\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Workspace-contained mode.
	if _, err := LoadCustomData(root, goodRel, schemaRel); err != nil {
		t.Fatalf("contained LoadCustomData valid failed: %v", err)
	}
	if _, err := LoadCustomData(root, badRel, schemaRel); err == nil || !strings.Contains(err.Error(), schemaRel) {
		t.Fatalf("contained LoadCustomData invalid expected schema path %q in error, got %v", schemaRel, err)
	}

	// Standalone plugin mode (empty baseDir with absolute path containing # and space).
	absGood := filepath.Join(root, filepath.FromSlash(goodRel))
	absBad := filepath.Join(root, filepath.FromSlash(badRel))
	absSchema := filepath.Join(root, filepath.FromSlash(schemaRel))
	if _, err := LoadCustomData("", absGood, absSchema); err != nil {
		t.Fatalf("standalone LoadCustomData valid failed: %v", err)
	}
	if _, err := LoadCustomData("", absBad, absSchema); err == nil || !strings.Contains(err.Error(), absSchema) {
		t.Fatalf("standalone LoadCustomData invalid expected schema path %q in error, got %v", absSchema, err)
	}
}

func TestValidateAgainstJSONSchemaBlocksExternalFiles(t *testing.T) {
	dir := t.TempDir()
	extPath := filepath.Join(dir, "external.json")
	if err := os.WriteFile(extPath, []byte(`{"type":"string"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	extURL := (&url.URL{
		Scheme: "file",
		Path:   "/" + strings.TrimPrefix(filepath.ToSlash(extPath), "/"),
	}).String()

	cases := []struct {
		name      string
		schemaRaw string
	}{
		{
			name:      "file url ref",
			schemaRaw: `{"$ref": "` + extURL + `"}`,
		},
		{
			name:      "relative external ref",
			schemaRaw: `{"$ref": "external.json"}`,
		},
		{
			name:      "file url metaschema",
			schemaRaw: `{"$schema": "` + extURL + `", "type": "string"}`,
		},
	}

	siblingSchemaPath := filepath.Join(dir, "schema #1.json")
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateAgainstJSONSchema(siblingSchemaPath, []byte(tc.schemaRaw), "hello")
			if err == nil {
				t.Fatalf("expected external schema load to be rejected for %s", tc.name)
			}
			if !strings.Contains(err.Error(), "compile schema") {
				t.Fatalf("expected compile schema error for %s, got %v", tc.name, err)
			}
		})
	}
}

func TestRenderTemplatesUnderscoreOutputsAndPartials(t *testing.T) {
	tmplDir := t.TempDir()
	writeFile := func(rel, content string) {
		t.Helper()
		dst := filepath.Join(tmplDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// All .tmpl files produce output, including names starting with an underscore.
	writeFile("_config.yml.tmpl", "module: {{.GoModule}}\ndb: {{.DB}}\n")
	writeFile("_redirects.tmpl", "/old /new 301\n")
	writeFile("nested/_headers.tmpl", "X-Module: {{.GoModule}}\n")

	// Templates lexically before partial files must still see all shared definitions.
	writeFile("a_summary.txt.tmpl", `{{template "banner" .GoModule}}|{{template "footer" .DB}}`)
	writeFile("__service__.go.tmpl", `{{template "go_header" .Project}}
package gen

const {{.Service.GoName}}Slug = {{quote .Service.Slug}}
`)
	writeFile("_svc___service__.txt.tmpl", `{{template "svc_line" .}}`)

	// Explicit .partial files provide shared definitions without being emitted.
	writeFile("z_helpers.partial", `{{define "go_header"}}// Code generated for {{.GoModule}}. DO NOT EDIT.{{end}}
{{define "svc_line"}}{{.Service.Slug}}:{{.Dialect}}{{end}}
{{define "footer"}}db={{.}}{{end}}`)
	writeFile("partials/_banner.partial", `{{define "banner"}}mod={{.}}{{end}}`)

	model := &ProjectModel{
		GoModule: "example.com/demo",
		DB:       "sqlite",
		Services: []*ServiceModel{
			{GoName: "BillingService", Slug: "billing"},
			{GoName: "AuditService", Slug: "audit"},
		},
	}

	emitted := make(map[string]string)
	if err := RenderTemplates(tmplDir, model, func(name string, body []byte) error {
		emitted[name] = string(body)
		return nil
	}); err != nil {
		t.Fatalf("RenderTemplates failed: %v", err)
	}

	want := map[string]string{
		"_config.yml":      "module: example.com/demo\ndb: sqlite\n",
		"_redirects":       "/old /new 301\n",
		"nested/_headers":  "X-Module: example.com/demo\n",
		"a_summary.txt":    "mod=example.com/demo|db=sqlite",
		"_svc_billing.txt": "billing:sqlite",
		"_svc_audit.txt":   "audit:sqlite",
		"billing.go":       "// Code generated for example.com/demo. DO NOT EDIT.\npackage gen\n\nconst BillingServiceSlug = \"billing\"\n",
		"audit.go":         "// Code generated for example.com/demo. DO NOT EDIT.\npackage gen\n\nconst AuditServiceSlug = \"audit\"\n",
	}

	if len(emitted) != len(want) {
		t.Fatalf("emitted file count = %d, want %d; emitted keys: %v", len(emitted), len(want), emitted)
	}
	for name, wantBody := range want {
		gotBody, ok := emitted[name]
		if !ok {
			t.Errorf("missing expected output file %q", name)
			continue
		}
		if gotBody != wantBody {
			t.Errorf("file %q =\n%q\nwant:\n%q", name, gotBody, wantBody)
		}
	}
}
