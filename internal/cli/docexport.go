package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func exportDocs(dir, out, format string, public bool) error {
	if format == "" {
		format = "md"
	}
	if format != "md" {
		return fmt.Errorf("unsupported export format %q (supported: md)", format)
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	cfg, err := LoadConfig(root)
	if err != nil {
		return err
	}
	if out == "" {
		suffix := "-prd.md"
		if public {
			suffix = "-public.md"
		}
		out = filepath.Join("out", cfg.Name+suffix)
	}
	dest, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "sf-docs-export-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	site, err := readSite(root, cfg.Name, public)
	if err != nil {
		return err
	}
	if dirExists(filepath.Join(root, "api")) || dirExists(filepath.Join(root, "schema", "api")) {
		ref, err := buildReference(root, tmp, cfg)
		if err != nil {
			return err
		}
		if public {
			ref = ref.publicView()
		}
		site.Reference = ref
	}

	content := renderExportMarkdown(site, public)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(dest, []byte(content), 0o644); err != nil {
		return err
	}
	fmt.Printf("Exported documentation: %s (%d bytes)\n", dest, len(content))
	return nil
}

func renderExportMarkdown(site docSite, public bool) string {
	var b strings.Builder
	title := site.Name + " 产品与技术规格说明书"
	if public {
		title = site.Name + " 公开接口文档"
	}
	fmt.Fprintf(&b, "# %s\n\n", title)
	if strings.TrimSpace(site.Headline) != "" {
		fmt.Fprintf(&b, "> %s\n\n", strings.TrimSpace(site.Headline))
	}
	if strings.TrimSpace(site.Intro) != "" {
		b.WriteString(strings.TrimSpace(site.Intro) + "\n\n")
	}

	b.WriteString("## 目录\n\n")
	if !public {
		b.WriteString("- [产品概览与模块全景](#产品概览与模块全景)\n")
		if len(site.Workflows) > 0 {
			b.WriteString("- [关键业务流程](#关键业务流程)\n")
		}
		b.WriteString("- [RBAC 与角色能力矩阵](#rbac-与角色能力矩阵)\n")
	}
	b.WriteString("- [API 接口](#api-接口)\n")
	b.WriteString("- [数据模型](#数据模型)\n")
	if !public {
		b.WriteString("- [领域事件目录](#领域事件目录)\n")
	}
	b.WriteString("- [错误目录](#错误目录)\n")
	if !public {
		b.WriteString("- [架构拓扑与数据库](#架构拓扑与数据库)\n")
		if len(site.Acceptance) > 0 {
			b.WriteString("- [验收场景矩阵](#验收场景矩阵)\n")
		}
	}
	b.WriteString("\n---\n\n")

	ref := site.Reference
	if ref == nil {
		return b.String()
	}

	if !public && ref.Docs != nil {
		b.WriteString(ref.productOverviewMarkdown(site) + "\n---\n\n")
		for _, mod := range site.Modules {
			b.WriteString(ref.moduleMarkdown(mod) + "\n---\n\n")
		}
		if len(site.Workflows) > 0 {
			b.WriteString(ref.workflowsMarkdown(site) + "\n---\n\n")
		}
		b.WriteString(ref.Docs.rbacMarkdown() + "\n---\n\n")
	}
	b.WriteString(ref.apiMarkdown() + "\n---\n\n")
	b.WriteString(ref.modelsMarkdown() + "\n---\n\n")
	if !public && ref.Docs != nil {
		b.WriteString(ref.Docs.eventMarkdown() + "\n---\n\n")
	}
	if ref.Docs != nil {
		b.WriteString(ref.Docs.errorMarkdown() + "\n---\n\n")
	}
	if !public {
		b.WriteString(ref.topologyMarkdown() + "\n---\n\n")
		b.WriteString(ref.databaseMarkdown(func(name string) string { return "`" + name + "`" }) + "\n")
		if len(site.Acceptance) > 0 {
			b.WriteString("\n---\n\n" + ref.acceptanceMarkdown(site) + "\n")
		}
	}
	return b.String()
}
