package cli

import (
	"bytes"
	"fmt"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"

	"schema-first-demo/templates"
)

type snippetData struct {
	Internal bool
	Domain   string
	Pascal   string
	Upper    string
	Table    string
}

// AddDomain renders a starter <domain>.proto and <domain>.sql query snippet into an existing project.
func AddDomain(projectDir, domain string) error {
	return addContract(projectDir, domain, "domain")
}

func addContract(projectDir, domain, kind string) error {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if !regexp.MustCompile("^[a-z][a-z0-9]*$").MatchString(domain) || token.Lookup(domain).IsKeyword() || domain == "internal" {
		return fmt.Errorf("expected a non-reserved Go name matching [a-z][a-z0-9]*")
	}
	absDir, err := filepath.Abs(projectDir)
	if err != nil {
		return err
	}
	cfg, err := LoadConfig(absDir)
	if err != nil {
		return err
	}

	if cfg.isReviewWorker() {
		return fmt.Errorf("review-worker does not support Go contracts")
	}
	data := snippetData{
		Internal: kind == "module",
		Domain:   domain,
		Pascal:   strings.ToUpper(domain[:1]) + domain[1:],
		Upper:    strings.ToUpper(domain),
		Table:    domain + "s",
	}
	targets := map[string]string{
		"snippets/domain.proto.tmpl": filepath.Join(absDir, cfg.Schema.BufDir, "proto", domain, "v1", domain+".proto"),
		"snippets/domain.sql.tmpl":   filepath.Join(absDir, cfg.Schema.DBDir, "queries", domain+".sql"),
	}
	if kind != "domain" {
		sub := ""
		if data.Internal {
			sub = privateRoot
		}
		targets = map[string]string{"snippets/service.proto.tmpl": filepath.Join(absDir, cfg.Schema.BufDir, "proto", sub, domain, "v1", domain+".proto")}
	}
	for _, dst := range targets {
		if _, err := os.Stat(dst); err == nil {
			return fmt.Errorf("file already exists: %s", dst)
		}
	}
	for src, dst := range targets {
		raw, err := os.ReadFile(filepath.Join(absDir, cfg.Templates.OverrideDir, src))
		if os.IsNotExist(err) {
			raw, err = fs.ReadFile(templates.FS, src)
		}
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
		if err := createFile(dst, buf.Bytes()); err != nil {
			return err
		}
		fmt.Printf("[ADD] created %s\n", dst)
	}
	return nil
}
