package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"schema-first-demo/templates"
)

// ExportTemplates extracts either the built-in codegen templates (`templates/codegen/`)
// or the full built-in project layout (`templates/kratos-layout/`) into outDir.
func ExportTemplates(outDir string, exportLayout bool) error {
	root := "codegen"
	label := "codegen templates"
	if exportLayout {
		root = "kratos-layout"
		label = "kratos-layout project template"
	}
	absOut, err := filepath.Abs(outDir)
	if err != nil {
		return err
	}
	count := 0
	err = templates.Walk(root, func(rel string, raw []byte) error {
		if !exportLayout {
			// The first directory groups built-ins by target, outside the override key.
			_, rel, _ = strings.Cut(rel, "/")
		}
		dst := filepath.Join(absOut, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		count++
		return os.WriteFile(dst, raw, 0o644)
	})
	if err != nil {
		return err
	}
	fmt.Printf("Exported %d %s file(s) to %s\n", count, label, absOut)
	if exportLayout {
		fmt.Printf("Customize and use with: sf new my-app -r %s --module example.com/my-app\n", outDir)
	} else {
		fmt.Printf("Override any *.tmpl file in %s and run `sf generate`.\n", outDir)
	}
	return nil
}

// InitCustomTemplate scaffolds a starter custom template directory demonstrating
// project-level and per-service (__service__) templates driven by sf.v1 options.
func InitCustomTemplate(outDir string) error {
	absOut, err := filepath.Abs(outDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(absOut, 0o755); err != nil {
		return err
	}

	matrix := `# API Policy Matrix

Module: ` + "`{{.GoModule}}`" + `

| Service | RPC | HTTP | Auth | Rate Limit | Cache | Idempotent | Audit |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
{{- range .Services}}
{{- $svc := .GoName}}
{{- range .Methods}}
| {{$svc}} | {{.GoName}} | {{if .HTTPMethod}}{{.HTTPMethod}} {{.HTTPPath}}{{else}}-{{end}} | {{if .Auth}}{{if .Auth.Public}}public{{else}}{{join .Auth.Permissions ","}}{{end}}{{else}}-{{end}} | {{if .RateLimit}}{{.RateLimit.RequestsPerMinute}}/m{{else}}-{{end}} | {{if .Cache}}{{.Cache.TTLSeconds}}s{{else}}-{{end}} | {{.Idempotent}} | {{.AuditLog}} |
{{- end}}
{{- end}}
`
	svcDoc := `# {{.Service.GoName}}

- **Domain**: {{.Service.Domain}}
- **Owner**: {{.Service.Owner}}
- **Table**: {{.Service.TableName}}
- **Methods**: {{len .Service.Methods}}
`
	if err := os.WriteFile(filepath.Join(absOut, "API_MATRIX.md.tmpl"), []byte(matrix), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(absOut, "__service___summary.md.tmpl"), []byte(svcDoc), 0o644); err != nil {
		return err
	}
	fmt.Printf("Initialized starter custom templates in %s\n", absOut)
	fmt.Println("Add to sf.yaml under codegen.custom, or invoke directly via `sf _plugin template` in buf.gen.yaml.")
	return nil
}
