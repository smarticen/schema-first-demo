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
	if dirExists(apiRoot(root)) {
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

	ref := site.Reference
	if ref == nil {
		return b.String()
	}
	// Build the index and body together. Explicit, stable anchors keep a
	// project name, translated heading or absent section from breaking links.
	b.WriteString("## 目录\n\n")
	var body strings.Builder
	add := func(anchor, title, markdown string) {
		fmt.Fprintf(&b, "- [%s](#sf-%s)\n", title, anchor)
		fmt.Fprintf(&body, "\n---\n\n<a id=\"sf-%s\"></a>\n\n%s\n", anchor, strings.TrimSpace(markdown))
	}
	if !public && ref.Docs != nil {
		add("overview", "产品概览与模块全景", ref.productOverviewMarkdown(site))
		for _, mod := range site.Modules {
			body.WriteString("\n---\n\n" + ref.moduleMarkdown(mod))
		}
		if len(site.Workflows) > 0 {
			add("workflows", "关键业务流程", ref.workflowsMarkdown(site))
		}
		if len(ref.Docs.Operations) != 0 {
			add("operations", "操作与视图", ref.Docs.operationMarkdown())
		}
		add("rbac", "RBAC 与策略矩阵", ref.policyMarkdown())
	}
	add("api", "API 接口", ref.apiMarkdown())
	add("models", "数据模型", ref.modelsMarkdown())
	if !public && ref.Docs != nil {
		add("events", "领域事件目录", ref.Docs.eventMarkdown())
		var execution strings.Builder
		for _, svc := range ref.Docs.Services {
			if md := executionMarkdown(svc); md != "" {
				fmt.Fprintf(&execution, "\n## %s\n\n%s\n", contractLabel(svc.FullName), md)
			}
		}
		if execution.Len() > 0 {
			add("execution", "端口与执行机制", "# 端口与执行机制\n"+execution.String())
		}
	}
	if ref.Docs != nil {
		add("errors", "错误目录", ref.Docs.errorMarkdown())
	}
	if !public {
		add("topology", "服务拓扑", ref.topologyMarkdown())
		add("database", "数据库", ref.databaseMarkdown(func(name string) string { return "`" + name + "`" }))
		if len(site.Acceptance) > 0 {
			add("acceptance", "验收场景矩阵", ref.acceptanceMarkdown(site))
		}
	}
	return b.String() + body.String()
}
