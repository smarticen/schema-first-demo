package cli

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"schema-first-demo/templates"
)

type snippetData struct {
	Domain string
	Pascal string
	Upper  string
	Table  string
}

// AddDomain renders a starter <domain>.proto and <domain>.sql query snippet into an existing project.
func AddDomain(projectDir, domain string) error {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" {
		return fmt.Errorf("domain name is required")
	}
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return err
	}
	cfg, err := LoadConfig(absDir)
	if err != nil {
		return err
	}

	data := snippetData{
		Domain: domain,
		Pascal: strings.ToUpper(domain[:1]) + domain[1:],
		Upper:  strings.ToUpper(domain),
		Table:  domain + "s",
	}
	targets := map[string]string{
		"snippets/domain.proto.tmpl": filepath.Join(absDir, cfg.Schema.BufDir, "proto", domain, "v1", domain+".proto"),
		"snippets/domain.sql.tmpl":   filepath.Join(absDir, cfg.Schema.DBDir, "queries", domain+".sql"),
	}
	for src, dst := range targets {
		if _, err := os.Stat(dst); err == nil {
			return fmt.Errorf("file already exists: %s", dst)
		}
		raw, err := fs.ReadFile(templates.FS, src)
		if err != nil {
			return err
		}
		t, err := template.New(src).Parse(string(raw))
		if err != nil {
			return err
		}
		var buf bytes.Buffer
		if err := t.Execute(&buf, data); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, buf.Bytes(), 0o644); err != nil {
			return err
		}
		fmt.Printf("[ADD] created %s\n", dst)
	}
	return nil
}
