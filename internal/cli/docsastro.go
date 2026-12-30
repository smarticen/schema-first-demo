package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

// docsOutputMarker identifies output directories owned by `sf docs build`.
// Astro emits hashed asset names, so a rebuild replaces the whole directory
// instead of trying to match stale files one by one.
const docsOutputMarker = ".sf-docs-output"

type astroSidebarBadge struct {
	Text    string `json:"text"`
	Variant string `json:"variant,omitempty"`
}

type astroSidebarItem struct {
	Label string             `json:"label"`
	Slug  string             `json:"slug"`
	Badge *astroSidebarBadge `json:"badge,omitempty"`
}

type astroSidebarGroup struct {
	Label     string             `json:"label"`
	Collapsed bool               `json:"collapsed,omitempty"`
	Items     []astroSidebarItem `json:"items"`
}

type siteMeta struct {
	Name       string              `json:"name"`
	IsPublic   bool                `json:"isPublic"`
	HasOpenAPI bool                `json:"hasOpenAPI"`
	Sidebar    []astroSidebarGroup `json:"sidebar"`
}

func jsonString(s string) string {
	raw, err := json.Marshal(s)
	if err != nil {
		return strconv.Quote(s)
	}
	return string(raw)
}

func writeStarlightProject(siteDir string, site docSite, pages []docPage, openapi []byte) error {
	if err := copyLayoutOnce("docs/starlight", siteDir); err != nil {
		return fmt.Errorf("write Astro Starlight scaffold: %w", err)
	}

	isPublic := site.Reference != nil && site.Reference.Public
	hasReference := site.Reference != nil
	hasC4 := hasReference && !isPublic && strings.TrimSpace(site.Reference.C4) != ""

	publicDir := filepath.Join(siteDir, "public")
	if err := os.MkdirAll(publicDir, 0o755); err != nil {
		return err
	}

	if hasReference {
		if err := os.WriteFile(filepath.Join(publicDir, "openapi.yaml"), openapi, 0o644); err != nil {
			return err
		}
		if hasC4 {
			c4Dir := filepath.Join(siteDir, "likec4")
			if err := os.MkdirAll(c4Dir, 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(c4Dir, "topology.c4"), []byte(site.Reference.C4), 0o644); err != nil {
				return err
			}
		}
	}

	// Emit raw Markdown mirrors and llms.txt / llms-full.txt (strictly respecting public mode)
	for _, p := range pages {
		rawTarget := filepath.Join(publicDir, "raw", filepath.FromSlash(p.Slug)+".md")
		if err := os.MkdirAll(filepath.Dir(rawTarget), 0o755); err != nil {
			return err
		}
		var mb strings.Builder
		fmt.Fprintf(&mb, "# %s\n\n", p.Title)
		if p.Summary != "" {
			fmt.Fprintf(&mb, "> %s\n\n", strings.TrimSpace(p.Summary))
		}
		body := strings.TrimLeft(p.Markdown, "\n")
		mb.WriteString(body)
		if !strings.HasSuffix(body, "\n") {
			mb.WriteString("\n")
		}
		if err := os.WriteFile(rawTarget, []byte(mb.String()), 0o644); err != nil {
			return err
		}
	}

	llmsTxt := buildLLMsIndex(site, pages, isPublic, hasReference)
	llmsFull := buildLLMsFull(site, pages, isPublic)
	if err := os.WriteFile(filepath.Join(publicDir, "llms.txt"), []byte(llmsTxt), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(publicDir, "llms-full.txt"), []byte(llmsFull), 0o644); err != nil {
		return err
	}

	// Emit site metadata consumed by astro.config.mjs
	meta := buildSiteMeta(site, pages, isPublic, hasReference)
	metaDir := filepath.Join(siteDir, "src", "data")
	if err := os.MkdirAll(metaDir, 0o755); err != nil {
		return err
	}
	metaJSON, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(metaDir, "site-meta.json"), metaJSON, 0o644); err != nil {
		return err
	}

	docsDir := filepath.Join(siteDir, "src", "content", "docs")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(docsDir, "index.md"), renderStarlightIndex(site, pages, hasReference, hasC4, isPublic), 0o644); err != nil {
		return err
	}

	for _, p := range pages {
		target := filepath.Join(docsDir, filepath.FromSlash(p.Slug)+".md")
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		var b strings.Builder
		b.WriteString("---\n")
		fmt.Fprintf(&b, "title: %s\n", jsonString(p.Title))
		if p.Summary != "" {
			fmt.Fprintf(&b, "description: %s\n", jsonString(strings.Join(strings.Fields(p.Summary), " ")))
		}
		b.WriteString("---\n\n")
		body := strings.TrimLeft(p.Markdown, "\n")
		b.WriteString(body)
		if !strings.HasSuffix(body, "\n") {
			b.WriteString("\n")
		}
		if err := os.WriteFile(target, []byte(b.String()), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func buildSiteMeta(site docSite, pages []docPage, isPublic, hasReference bool) siteMeta {
	return siteMeta{
		Name:       site.Name,
		IsPublic:   isPublic,
		HasOpenAPI: hasReference,
		Sidebar:    buildAstroSidebar(pages),
	}
}

func buildLLMsIndex(site docSite, pages []docPage, isPublic, hasReference bool) string {
	var b strings.Builder
	title := site.Name + " 文档"
	if isPublic {
		title = site.Name + " 公开 API 文档"
	}
	fmt.Fprintf(&b, "# %s\n\n", title)
	if h := strings.TrimSpace(site.Headline); h != "" {
		fmt.Fprintf(&b, "> %s\n\n", h)
	}
	if intro := strings.TrimSpace(site.Intro); intro != "" {
		b.WriteString(intro + "\n\n")
	}
	b.WriteString("## 机器可读入口\n\n")
	b.WriteString("- [llms-full.txt](/llms-full.txt): 全站合并 Markdown 文档\n")
	if hasReference {
		b.WriteString("- [openapi.yaml](/openapi.yaml): OpenAPI 契约定义\n")
	}
	b.WriteString("\n")

	var groupOrder []string
	grouped := map[string][]docPage{}
	for _, p := range pages {
		g := p.Group
		if g == "" {
			g = "概览"
		}
		if _, ok := grouped[g]; !ok {
			groupOrder = append(groupOrder, g)
		}
		grouped[g] = append(grouped[g], p)
	}
	for _, g := range groupOrder {
		fmt.Fprintf(&b, "## %s\n\n", g)
		for _, p := range grouped[g] {
			line := fmt.Sprintf("- [%s](/raw/%s.md)", p.Title, p.Slug)
			if s := strings.TrimSpace(p.Summary); s != "" {
				line += ": " + strings.Join(strings.Fields(s), " ")
			}
			b.WriteString(line + "\n")
		}
		b.WriteString("\n")
	}
	return b.String()
}

func buildLLMsFull(site docSite, pages []docPage, isPublic bool) string {
	var b strings.Builder
	title := site.Name + " 完整文档"
	if isPublic {
		title = site.Name + " 公开接口文档"
	}
	fmt.Fprintf(&b, "# %s\n\n", title)
	if h := strings.TrimSpace(site.Headline); h != "" {
		fmt.Fprintf(&b, "> %s\n\n", h)
	}
	for _, p := range pages {
		fmt.Fprintf(&b, "\n---\n\n# %s\n\n", p.Title)
		if p.Summary != "" {
			fmt.Fprintf(&b, "> %s\n\n", strings.TrimSpace(p.Summary))
		}
		body := strings.TrimLeft(p.Markdown, "\n")
		b.WriteString(body)
		if !strings.HasSuffix(body, "\n") {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func buildAstroSidebar(pages []docPage) []astroSidebarGroup {
	overview := astroSidebarGroup{
		Label: "概览",
		Items: []astroSidebarItem{{Label: "首页", Slug: "index"}},
	}
	consumed := map[string]bool{}
	for _, p := range pages {
		if p.Slug == "architecture/topology" {
			overview.Items = append(overview.Items, astroSidebarItem{Label: p.Title, Slug: p.Slug})
			consumed[p.Slug] = true
		}
	}
	var groups []astroSidebarGroup
	byLabel := map[string]int{}
	addItem := func(label string, item astroSidebarItem) {
		idx, ok := byLabel[label]
		if !ok {
			byLabel[label] = len(groups)
			groups = append(groups, astroSidebarGroup{Label: label, Items: []astroSidebarItem{item}})
			return
		}
		groups[idx].Items = append(groups[idx].Items, item)
	}
	for _, p := range pages {
		if consumed[p.Slug] {
			continue
		}
		item := astroSidebarItem{Label: p.Title, Slug: p.Slug}
		if p.Badge != "" {
			item.Badge = &astroSidebarBadge{Text: p.Badge, Variant: p.BadgeVariant}
		}
		if p.Group == "" {
			overview.Items = append(overview.Items, item)
			continue
		}
		addItem(p.Group, item)
	}
	for i := range groups {
		if groups[i].Label == "数据库" && len(groups[i].Items) > 6 {
			groups[i].Collapsed = true
		}
	}
	return append([]astroSidebarGroup{overview}, groups...)
}

func renderStarlightIndex(site docSite, pages []docPage, hasReference, hasC4, isPublic bool) []byte {
	description := strings.TrimSpace(site.Intro)
	if description == "" {
		description = "由 sf docs build 从 Schema 生成 Markdown，并通过 Astro Starlight 静态构建的文档站。"
	}
	tagline := strings.TrimSpace(site.Headline)
	if tagline == "" {
		tagline = "从 Schema 自动生成的完整开发文档"
	}
	hasSlug := func(slug string) bool {
		for _, p := range pages {
			if p.Slug == slug {
				return true
			}
		}
		return false
	}

	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "title: %s\n", jsonString(site.Name))
	fmt.Fprintf(&b, "description: %s\n", jsonString(strings.Join(strings.Fields(description), " ")))
	b.WriteString("template: splash\n")
	b.WriteString("hero:\n")
	fmt.Fprintf(&b, "  tagline: %s\n", jsonString(tagline))
	if hasReference {
		b.WriteString("  actions:\n")
		actions := []struct{ text, link, variant string }{
			{"浏览 API 接口", "/api/", "primary"},
		}
		if isPublic {
			if hasSlug("specs/error-catalog") {
				actions = append(actions, struct{ text, link, variant string }{"错误目录", "/specs/error-catalog/", "secondary"})
			}
			actions = append(actions, struct{ text, link, variant string }{"llms.txt", "/llms.txt", "minimal"})
		} else {
			if hasC4 || hasSlug("architecture/topology") {
				actions = append(actions, struct{ text, link, variant string }{"探索架构拓扑", "/architecture/topology/", "secondary"})
			} else if hasSlug("product/overview") {
				actions = append(actions, struct{ text, link, variant string }{"产品概览", "/product/overview/", "secondary"})
			}
			if hasSlug("ai-context/overview") {
				actions = append(actions, struct{ text, link, variant string }{"AI 上下文", "/ai-context/overview/", "minimal"})
			}
		}
		for _, action := range actions {
			fmt.Fprintf(&b, "    - text: %s\n      link: %s\n      variant: %s\n",
				jsonString(action.text), jsonString(action.link), action.variant)
		}
	}
	b.WriteString("---\n\n")

	type homeCardItem struct {
		Title       string
		Description string
		Href        string
	}
	var items []homeCardItem
	if !hasReference {
		for _, page := range pages {
			items = append(items, homeCardItem{Title: page.Title, Description: page.Summary, Href: "/" + page.Slug + "/"})
		}
	} else if isPublic {
		items = append(items, homeCardItem{Title: "API 接口参考", Description: "由 OpenAPI 契约生成的 HTTP 端点与请求/响应模型。", Href: "/api/"})
		if hasSlug("reference/models") {
			items = append(items, homeCardItem{Title: "数据模型", Description: "公开接口使用的消息模式、枚举与字段说明。", Href: "/reference/models/"})
		}
		if hasSlug("specs/error-catalog") {
			items = append(items, homeCardItem{Title: "错误目录", Description: "统一错误码、HTTP 状态码、重试策略与 i18n Key。", Href: "/specs/error-catalog/"})
		}
		items = append(items, homeCardItem{Title: "AI / Agent 入口", Description: "提供 llms.txt 索引与全站纯净 Markdown (llms-full.txt)。", Href: "/llms.txt"})
	} else {
		if hasSlug("product/overview") {
			items = append(items, homeCardItem{Title: "产品概览与角色", Description: "产品定位、核心原则、目标角色权限与领域模块全景。", Href: "/product/overview/"})
		}
		items = append(items, homeCardItem{Title: "API 接口参考", Description: "OpenAPI 交互式端点目录。", Href: "/api/"})
		if hasSlug("architecture/topology") {
			items = append(items, homeCardItem{Title: "交互式架构拓扑", Description: "由 Protobuf 自动生成的 LikeC4 分层视图与依赖图。", Href: "/architecture/topology/"})
		}
		if hasSlug("database/overview") {
			items = append(items, homeCardItem{Title: "数据库与 ER 图", Description: "版本化迁移回放后的表结构、索引、约束与外键关系。", Href: "/database/overview/"})
		}
		if hasSlug("specs/rbac-matrix") {
			items = append(items, homeCardItem{Title: "治理与策略矩阵", Description: "RBAC 权限透视、错误码、领域事件、配置与 PII 清单。", Href: "/specs/rbac-matrix/"})
		}
		if hasSlug("ai-context/overview") {
			items = append(items, homeCardItem{Title: "AI 上下文包", Description: "面向编码助手的服务级上下文包与全站 llms.txt。", Href: "/ai-context/overview/"})
		}
	}
	if len(items) != 0 {
		b.WriteString("## 文档导航\n\n")
		for _, item := range items {
			if item.Description != "" {
				fmt.Fprintf(&b, "- [%s](%s) — %s\n", item.Title, item.Href, item.Description)
			} else {
				fmt.Fprintf(&b, "- [%s](%s)\n", item.Title, item.Href)
			}
		}
	}

	if !isPublic && len(site.Modules) > 0 {
		rows := make([][]string, 0, len(site.Modules))
		for _, m := range site.Modules {
			name := m.Name
			if m.ID != "" {
				slugID := strings.ReplaceAll(strings.ToLower(m.ID), "_", "-")
				name = fmt.Sprintf("[%s](/product/module-%s/)", m.Name, slugID)
			}
			rows = append(rows, []string{name, m.Phase, m.Summary})
		}
		b.WriteString("\n## 产品模块全景\n\n")
		b.WriteString(mdTable([]string{"模块", "阶段", "说明"}, rows))
	}
	return []byte(b.String())
}

func runPnpm(dir string, env []string, args ...string) error {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", append([]string{"/c", "pnpm"}, args...)...)
	} else {
		cmd = exec.Command("pnpm", args...)
	}
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err := cmd.Run()
	if err != nil && runtime.GOOS != "windows" && errors.Is(err, syscall.ENOEXEC) {
		if pnpmPath, lookErr := exec.LookPath("pnpm"); lookErr == nil {
			retry := exec.Command("sh", append([]string{pnpmPath}, args...)...)
			retry.Dir = dir
			retry.Env = env
			retry.Stdout = os.Stdout
			retry.Stderr = os.Stderr
			err = retry.Run()
		}
	}
	if err != nil {
		return fmt.Errorf("pnpm %s: %w (Node.js and pnpm are required for Astro Starlight docs)", strings.Join(args, " "), err)
	}
	return nil
}
