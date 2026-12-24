package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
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

const starlightAssetRoot = "docsassets/starlight"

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

type siteNavLink struct {
	Label  string `json:"label"`
	Href   string `json:"href"`
	Prefix string `json:"prefix"`
}

type siteMetric struct {
	Label string `json:"label"`
	Value any    `json:"value"`
	Hint  string `json:"hint,omitempty"`
}

type siteFeaturedRoute struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Label  string `json:"label"`
	Href   string `json:"href"`
}

type siteMeta struct {
	Name           string              `json:"name"`
	Headline       string              `json:"headline"`
	Intro          string              `json:"intro"`
	IsPublic       bool                `json:"isPublic"`
	HasOpenAPI     bool                `json:"hasOpenAPI"`
	HasC4          bool                `json:"hasC4"`
	HasLLMs        bool                `json:"hasLLMs"`
	NavLinks       []siteNavLink       `json:"navLinks"`
	Metrics        []siteMetric        `json:"metrics"`
	FeaturedRoutes []siteFeaturedRoute `json:"featuredRoutes"`
	RawPages       map[string]string   `json:"rawPages"`
}

func jsonString(s string) string {
	raw, err := json.Marshal(s)
	if err != nil {
		return strconv.Quote(s)
	}
	return string(raw)
}

func writeStarlightProject(siteDir string, site docSite, pages []docPage, openapi []byte) error {
	if err := fs.WalkDir(starlightAssets, starlightAssetRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(starlightAssetRoot, p)
		if err != nil {
			return err
		}
		target := filepath.Join(siteDir, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		raw, err := fs.ReadFile(starlightAssets, p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, raw, 0o644)
	}); err != nil {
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
	rawPages := map[string]string{}
	for _, p := range pages {
		rawURL := "/raw/" + p.Slug + ".md"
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
		rawPages[p.Slug] = rawURL
	}

	llmsTxt := buildLLMsIndex(site, pages, isPublic, hasReference)
	llmsFull := buildLLMsFull(site, pages, isPublic)
	if err := os.WriteFile(filepath.Join(publicDir, "llms.txt"), []byte(llmsTxt), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(publicDir, "llms-full.txt"), []byte(llmsFull), 0o644); err != nil {
		return err
	}

	// Emit site metadata consumed by Starlight overrides (Header, Hero, Head, SiteTitle, Footer)
	meta := buildSiteMeta(site, pages, rawPages, isPublic, hasReference, hasC4)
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

	sidebar, err := buildAstroSidebar(pages, hasReference)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(siteDir, "astro.config.mjs"), renderAstroConfig(site, sidebar, hasReference, isPublic), 0o644); err != nil {
		return err
	}

	docsDir := filepath.Join(siteDir, "src", "content", "docs")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(docsDir, "index.mdx"), renderStarlightIndex(site, pages, hasReference, hasC4, isPublic), 0o644); err != nil {
		return err
	}

	for _, p := range pages {
		ext := ".md"
		content := p.Markdown
		if strings.TrimSpace(p.MDX) != "" {
			ext = ".mdx"
			content = p.MDX
		}
		target := filepath.Join(docsDir, filepath.FromSlash(p.Slug)+ext)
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
		body := strings.TrimLeft(content, "\n")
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

func buildSiteMeta(site docSite, pages []docPage, rawPages map[string]string, isPublic, hasReference, hasC4 bool) siteMeta {
	headline := strings.TrimSpace(site.Headline)
	if headline == "" {
		headline = "从 Schema 单一事实来源自动构建的现代化文档"
	}
	intro := strings.TrimSpace(site.Intro)
	if intro == "" {
		intro = "接口契约、数据模型、错误目录与架构拓扑始终与 Protobuf / SQL 迁移保持同步。"
	}
	meta := siteMeta{
		Name:       site.Name,
		Headline:   headline,
		Intro:      intro,
		IsPublic:   isPublic,
		HasOpenAPI: hasReference,
		HasC4:      hasC4,
		HasLLMs:    true,
		RawPages:   rawPages,
	}

	hasSlug := func(slug string) bool {
		for _, p := range pages {
			if p.Slug == slug {
				return true
			}
		}
		return false
	}

	if isPublic {
		if hasReference {
			meta.NavLinks = append(meta.NavLinks, siteNavLink{Label: "API 接口", Href: "/api/", Prefix: "/api"})
		}
		if hasSlug("reference/models") {
			meta.NavLinks = append(meta.NavLinks, siteNavLink{Label: "数据模型", Href: "/reference/models/", Prefix: "/reference"})
		}
		if hasSlug("specs/error-catalog") {
			meta.NavLinks = append(meta.NavLinks, siteNavLink{Label: "错误目录", Href: "/specs/error-catalog/", Prefix: "/specs"})
		}
	} else {
		if hasSlug("product/overview") {
			meta.NavLinks = append(meta.NavLinks, siteNavLink{Label: "产品规格", Href: "/product/overview/", Prefix: "/product"})
		}
		if hasReference {
			meta.NavLinks = append(meta.NavLinks, siteNavLink{Label: "API 接口", Href: "/api/", Prefix: "/api"})
		}
		if hasSlug("architecture/topology") {
			meta.NavLinks = append(meta.NavLinks, siteNavLink{Label: "架构拓扑", Href: "/architecture/topology/", Prefix: "/architecture"})
		}
		for _, p := range pages {
			if strings.HasPrefix(p.Slug, "services/") {
				meta.NavLinks = append(meta.NavLinks, siteNavLink{Label: "服务", Href: "/" + p.Slug + "/", Prefix: "/services"})
				break
			}
		}
		if hasSlug("database/overview") {
			meta.NavLinks = append(meta.NavLinks, siteNavLink{Label: "数据库", Href: "/database/overview/", Prefix: "/database"})
		}
		if hasSlug("specs/rbac-matrix") {
			meta.NavLinks = append(meta.NavLinks, siteNavLink{Label: "治理", Href: "/specs/rbac-matrix/", Prefix: "/specs"})
		}
		if hasSlug("ai-context/overview") {
			meta.NavLinks = append(meta.NavLinks, siteNavLink{Label: "AI 上下文", Href: "/ai-context/overview/", Prefix: "/ai-context"})
		}
	}

	if hasReference && site.Reference.Docs != nil {
		docs := site.Reference.Docs
		publicSvcs := 0
		rpcTotal := 0
		var routePools [][]siteFeaturedRoute
		for _, s := range docs.Services {
			if !s.Internal {
				publicSvcs++
			}
			rpcTotal += len(s.Methods)
			if isPublic && s.Internal {
				continue
			}
			var pool []siteFeaturedRoute
			for _, m := range s.Methods {
				if m.HTTPPath == "" {
					continue
				}
				href := "/api/"
				if !isPublic {
					href = "/services/" + s.Slug + "/#" + strings.ToLower(m.Name)
				}
				label := s.Name
				if isPublic {
					label = m.Name
				}
				pool = append(pool, siteFeaturedRoute{
					Method: strings.ToUpper(m.HTTPMethod),
					Path:   m.HTTPPath,
					Label:  label,
					Href:   href,
				})
			}
			if len(pool) > 0 {
				routePools = append(routePools, pool)
			}
		}
		picked := make([]map[int]bool, len(routePools))
		for i := range routePools {
			picked[i] = map[int]bool{}
		}
		usedMethods := map[string]bool{}
		seenKey := map[string]bool{}
		// Pass 1: maximize HTTP method diversity across distinct services.
		for i, pool := range routePools {
			if len(meta.FeaturedRoutes) >= 5 {
				break
			}
			for j, r := range pool {
				key := r.Method + " " + r.Path
				if usedMethods[r.Method] || seenKey[key] {
					continue
				}
				meta.FeaturedRoutes = append(meta.FeaturedRoutes, r)
				picked[i][j] = true
				usedMethods[r.Method] = true
				seenKey[key] = true
				break
			}
		}
		// Pass 2: fill remaining slots round-robin across services not yet exhausted.
		for len(meta.FeaturedRoutes) < 5 {
			added := false
			for i, pool := range routePools {
				nextIdx := -1
				for j := range pool {
					if !picked[i][j] {
						nextIdx = j
						break
					}
				}
				if nextIdx >= 0 {
					r := pool[nextIdx]
					picked[i][nextIdx] = true
					added = true
					key := r.Method + " " + r.Path
					if seenKey[key] {
						continue
					}
					meta.FeaturedRoutes = append(meta.FeaturedRoutes, r)
					seenKey[key] = true
					if len(meta.FeaturedRoutes) >= 5 {
						break
					}
				}
			}
			if !added {
				break
			}
		}
		if isPublic {
			if publicSvcs > 0 {
				meta.Metrics = append(meta.Metrics, siteMetric{Label: "公开服务", Value: publicSvcs})
			}
			if rpcTotal > 0 {
				meta.Metrics = append(meta.Metrics, siteMetric{Label: "公开接口", Value: rpcTotal})
			}
			if len(docs.Errors) > 0 {
				meta.Metrics = append(meta.Metrics, siteMetric{Label: "错误码", Value: len(docs.Errors)})
			}
			if schemas := anyMap(anyMap(site.Reference.API["components"])["schemas"]); len(schemas) > 0 {
				meta.Metrics = append(meta.Metrics, siteMetric{Label: "数据模型", Value: len(schemas)})
			}
		} else {
			meta.Metrics = append(meta.Metrics, siteMetric{Label: "服务与模块", Value: len(docs.Services)})
			meta.Metrics = append(meta.Metrics, siteMetric{Label: "RPC 接口", Value: rpcTotal})
			if site.Reference.DB != nil && len(site.Reference.DB.Tables) > 0 {
				meta.Metrics = append(meta.Metrics, siteMetric{Label: "数据表", Value: len(site.Reference.DB.Tables)})
			}
			if len(docs.Events) > 0 {
				meta.Metrics = append(meta.Metrics, siteMetric{Label: "领域事件", Value: len(docs.Events)})
			}
			if len(docs.Errors) > 0 {
				meta.Metrics = append(meta.Metrics, siteMetric{Label: "错误码", Value: len(docs.Errors)})
			}
		}
	}
	return meta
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

func buildAstroSidebar(pages []docPage, hasReference bool) (string, error) {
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
	overviewJSON, err := json.Marshal(overview)
	if err != nil {
		return "", err
	}
	var productParts []string
	var otherParts []string
	for _, g := range groups {
		raw, err := json.Marshal(g)
		if err != nil {
			return "", err
		}
		if g.Label == "产品规格" {
			productParts = append(productParts, string(raw))
		} else {
			otherParts = append(otherParts, string(raw))
		}
	}
	parts := []string{string(overviewJSON)}
	parts = append(parts, productParts...)
	if hasReference {
		parts = append(parts, "...openAPISidebarGroups")
	}
	parts = append(parts, otherParts...)
	return strings.Join(parts, ",\n        "), nil
}

func renderAstroConfig(site docSite, sidebar string, hasReference, isPublic bool) []byte {
	var b strings.Builder
	b.WriteString(`import { defineConfig } from "astro/config";
import starlight from "@astrojs/starlight";
import mermaid from "astro-mermaid";
`)
	if hasReference {
		b.WriteString(`import starlightOpenAPI, { openAPISidebarGroups } from "starlight-openapi";
`)
	}
	title := site.Name + " 开发文档"
	if isPublic {
		title = site.Name + " API 文档"
	}
	// starlight-openapi@0.22.1 replaces userConfig.expressiveCode with
	// { removeUnusedThemes: false } during config:setup instead of merging it,
	// so re-apply our Expressive Code themes/overrides in a plugin registered
	// right after starlightOpenAPI.
	b.WriteString(`
const sfExpressiveCode = {
  themes: ["github-dark", "github-light"],
  removeUnusedThemes: false,
  styleOverrides: {
    borderRadius: "8px",
    borderColor: "var(--sf-border)",
    codeFontFamily: "var(--sl-font-mono)",
    codeFontSize: "0.8125rem",
    frames: {
      frameBoxShadowCssValue: "none",
      tooltipSuccessBackground: "#0284c7",
    },
  },
};

function sfExpressiveCodePlugin() {
  return {
    name: "sf-expressive-code",
    hooks: {
      "config:setup": ({ updateConfig }) => {
        updateConfig({ expressiveCode: sfExpressiveCode });
      },
    },
  };
}

export default defineConfig({
  integrations: [
    mermaid({ autoTheme: true }),
    starlight({
`)
	fmt.Fprintf(&b, "      title: %s,\n", jsonString(title))
	b.WriteString(`      favicon: "/favicon.svg",
      defaultLocale: "root",
      locales: {
        root: { label: "简体中文", lang: "zh-CN" },
      },
      customCss: ["./src/styles/custom.css"],
      expressiveCode: sfExpressiveCode,
      components: {
        Head: "./src/components/overrides/Head.astro",
        Header: "./src/components/overrides/Header.astro",
        SiteTitle: "./src/components/overrides/SiteTitle.astro",
        ThemeSelect: "./src/components/overrides/ThemeSelect.astro",
        PageTitle: "./src/components/overrides/PageTitle.astro",
        Hero: "./src/components/overrides/Hero.astro",
        Footer: "./src/components/overrides/Footer.astro",
      },
      plugins: [
`)
	if hasReference {
		b.WriteString(`        starlightOpenAPI([
          {
            base: "api",
            schema: "./public/openapi.yaml",
            sidebar: { label: "API 接口", collapsed: true },
          },
        ]),
`)
	}
	b.WriteString(`        sfExpressiveCodePlugin(),
      ],
`)
	fmt.Fprintf(&b, "      sidebar: [\n        %s\n      ],\n", sidebar)
	b.WriteString(`    }),
  ],
});
`)
	return []byte(b.String())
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
	b.WriteString("import HomeGrid from \"../../components/docs/HomeGrid.astro\";\n")
	if !isPublic && len(site.Modules) > 0 {
		b.WriteString("import ModuleCards from \"../../components/docs/ModuleCards.astro\";\n")
	}

	type homeCardItem struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Href        string `json:"href"`
		Icon        string `json:"icon"`
	}
	var items []homeCardItem
	if isPublic {
		if hasReference {
			items = append(items, homeCardItem{Title: "API 接口参考", Description: "由 OpenAPI 契约生成的 HTTP 端点与请求/响应模型。", Href: "/api/", Icon: "api"})
		}
		if hasSlug("reference/models") {
			items = append(items, homeCardItem{Title: "数据模型", Description: "公开接口使用的消息模式、枚举与字段说明。", Href: "/reference/models/", Icon: "box"})
		}
		if hasSlug("specs/error-catalog") {
			items = append(items, homeCardItem{Title: "错误目录", Description: "统一错误码、HTTP 状态码、重试策略与 i18n Key。", Href: "/specs/error-catalog/", Icon: "alert"})
		}
		items = append(items, homeCardItem{Title: "AI / Agent 入口", Description: "提供 llms.txt 索引与全站纯净 Markdown (llms-full.txt)。", Href: "/llms.txt", Icon: "sparkles"})
	} else {
		if hasSlug("product/overview") {
			items = append(items, homeCardItem{Title: "产品概览与角色", Description: "产品定位、核心原则、目标角色权限与领域模块全景。", Href: "/product/overview/", Icon: "book"})
		}
		if hasReference {
			items = append(items, homeCardItem{Title: "API 接口参考", Description: "OpenAPI 交互式端点目录，附 cURL 与 grpcurl 示例。", Href: "/api/", Icon: "api"})
		}
		if hasSlug("architecture/topology") {
			items = append(items, homeCardItem{Title: "交互式架构拓扑", Description: "由 Protobuf sf.v1 自动生成的 LikeC4 分层视图与依赖图。", Href: "/architecture/topology/", Icon: "layers"})
		}
		if hasSlug("database/overview") {
			items = append(items, homeCardItem{Title: "数据库与 ER 图", Description: "版本化迁移回放后的表结构、索引、约束与外键关系。", Href: "/database/overview/", Icon: "database"})
		}
		if hasSlug("specs/rbac-matrix") {
			items = append(items, homeCardItem{Title: "治理与策略矩阵", Description: "RBAC 权限透视、错误码、领域事件、配置与 PII 清单。", Href: "/specs/rbac-matrix/", Icon: "shield"})
		}
		if hasSlug("ai-context/overview") {
			items = append(items, homeCardItem{Title: "AI 上下文包", Description: "面向编码助手的服务级上下文包与全站 llms.txt。", Href: "/ai-context/overview/", Icon: "sparkles"})
		}
	}
	rawItems, _ := json.Marshal(items)
	b.WriteString("\n## 文档导航\n\n")
	fmt.Fprintf(&b, "<HomeGrid items={%s} />\n", string(rawItems))

	if !isPublic && len(site.Modules) > 0 {
		type jsMod struct {
			ID       string   `json:"id"`
			Name     string   `json:"name"`
			Phase    string   `json:"phase"`
			Summary  string   `json:"summary"`
			Services []string `json:"services"`
		}
		mods := make([]jsMod, 0, len(site.Modules))
		for _, m := range site.Modules {
			mods = append(mods, jsMod{
				ID:       m.ID,
				Name:     m.Name,
				Phase:    m.Phase,
				Summary:  m.Summary,
				Services: m.Services,
			})
		}
		raw, _ := json.Marshal(mods)
		b.WriteString("\n## 产品模块全景\n\n")
		fmt.Fprintf(&b, "<ModuleCards modules={%s} cols={3} />\n", string(raw))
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
