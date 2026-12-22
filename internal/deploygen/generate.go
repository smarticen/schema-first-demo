// Package deploygen renders and structurally validates Docker, docker-compose,
// Kubernetes (Kustomize), and deployment documentation artifacts from Schema IR.
package deploygen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"schema-first-demo/internal/ir"
	"schema-first-demo/internal/tmplpack"
	"schema-first-demo/templates"
)

// Generate writes gen/ir/schema-ir.json, renders built-in templates/deploy/,
// and layers optional project-level overrides from overrideDir (e.g. .sf/templates/deploy).
func Generate(projectDir string, schemaIR *ir.SchemaIR, overrideDir string) error {
	irPath := filepath.Join(projectDir, "gen", "ir", "schema-ir.json")
	if err := os.MkdirAll(filepath.Dir(irPath), 0o755); err != nil {
		return err
	}
	rawIR, err := json.MarshalIndent(schemaIR, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal schema-ir.json: %w", err)
	}
	if err := os.WriteFile(irPath, append(rawIR, '\n'), 0o644); err != nil {
		return err
	}

	deployOut := filepath.Join(projectDir, filepath.FromSlash(schemaIR.Deploy.OutDir))
	docsDeployOut := filepath.Join(projectDir, "gen", "docs", "deploy")
	_ = os.RemoveAll(deployOut)
	_ = os.RemoveAll(docsDeployOut)
	if err := os.MkdirAll(deployOut, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(docsDeployOut, 0o755); err != nil {
		return err
	}

	if err := renderDeployFS(templates.FS, "deploy", deployOut, docsDeployOut, schemaIR, true); err != nil {
		return err
	}

	// Optional project-level override directory (.sf/templates/deploy)
	deployOverride := filepath.Join(overrideDir, "deploy")
	if st, err := os.Stat(deployOverride); err == nil && st.IsDir() {
		fmt.Printf("  applying deploy template overrides from %s\n", deployOverride)
		if err := renderDeployFS(os.DirFS(deployOverride), ".", deployOut, docsDeployOut, schemaIR, false); err != nil {
			return err
		}
	}
	return nil
}

func shouldSkipTarget(rel string, schemaIR *ir.SchemaIR) bool {
	base := filepath.Base(rel)
	isWeb := strings.Contains(base, ".web.") || strings.HasPrefix(base, "web-")
	isDocs := strings.Contains(base, ".docs.") || strings.HasPrefix(base, "docs-")
	if isWeb && !schemaIR.Targets.TSEnabled {
		return true
	}
	if isDocs && !schemaIR.Targets.PortalEnabled {
		return true
	}
	return false
}

func renderDeployFS(src fs.FS, root, deployOut, docsDeployOut string, schemaIR *ir.SchemaIR, filterTargets bool) error {
	return fs.WalkDir(src, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel := p
		if root != "." {
			rel = strings.TrimPrefix(p, root+"/")
		}
		if filterTargets && shouldSkipTarget(rel, schemaIR) {
			return nil
		}
		isTmpl := strings.HasSuffix(rel, ".tmpl")
		outRel := strings.TrimSuffix(rel, ".tmpl")

		dstPath := filepath.Join(deployOut, filepath.FromSlash(outRel))
		if strings.HasPrefix(outRel, "docs/") {
			docRel := strings.TrimPrefix(outRel, "docs/")
			dstPath = filepath.Join(docsDeployOut, filepath.FromSlash(docRel))
		}

		raw, err := fs.ReadFile(src, p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
			return err
		}
		if !isTmpl {
			return os.WriteFile(dstPath, raw, 0o644)
		}
		tmpl, err := template.New(outRel).Funcs(tmplpack.FuncMap()).Parse(string(raw))
		if err != nil {
			return fmt.Errorf("parse deploy template %s: %w", p, err)
		}
		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, schemaIR); err != nil {
			return fmt.Errorf("render deploy template %s: %w", p, err)
		}
		return os.WriteFile(dstPath, buf.Bytes(), 0o644)
	})
}
