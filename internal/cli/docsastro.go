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

type astroSidebarItem struct {
	Label string `json:"label"`
	Slug  string `json:"slug"`
}

type astroSidebarGroup struct {
	Label string             `json:"label"`
	Items []astroSidebarItem `json:"items"`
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

	hasReference := site.Reference != nil
	if hasReference {
		publicDir := filepath.Join(siteDir, "public")
		if err := os.MkdirAll(publicDir, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(publicDir, "openapi.yaml"), openapi, 0o644); err != nil {
			return err
		}
		if strings.TrimSpace(site.Reference.C4) != "" {
			c4Dir := filepath.Join(siteDir, "likec4")
			if err := os.MkdirAll(c4Dir, 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(c4Dir, "topology.c4"), []byte(site.Reference.C4), 0o644); err != nil {
				return err
			}
		}
	}

	sidebar, err := buildAstroSidebar(pages, hasReference)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(siteDir, "astro.config.mjs"), renderAstroConfig(site, sidebar, hasReference), 0o644); err != nil {
		return err
	}

	docsDir := filepath.Join(siteDir, "src", "content", "docs")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(docsDir, "index.mdx"), renderStarlightIndex(site, hasReference), 0o644); err != nil {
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
		if p.Group == "" {
			overview.Items = append(overview.Items, item)
			continue
		}
		addItem(p.Group, item)
	}
	overviewJSON, err := json.Marshal(overview)
	if err != nil {
		return "", err
	}
	parts := []string{string(overviewJSON)}
	if hasReference {
		parts = append(parts, "...openAPISidebarGroups")
	}
	for _, g := range groups {
		raw, err := json.Marshal(g)
		if err != nil {
			return "", err
		}
		parts = append(parts, string(raw))
	}
	return strings.Join(parts, ",\n        "), nil
}

func renderAstroConfig(site docSite, sidebar string, hasReference bool) []byte {
	var b strings.Builder
	b.WriteString(`import { defineConfig } from "astro/config";
import starlight from "@astrojs/starlight";
import mermaid from "astro-mermaid";
`)
	if hasReference {
		b.WriteString(`import starlightOpenAPI, { openAPISidebarGroups } from "starlight-openapi";
`)
	}
	b.WriteString(`
export default defineConfig({
  integrations: [
    mermaid({ autoTheme: true }),
    starlight({
`)
	fmt.Fprintf(&b, "      title: %s,\n", jsonString(site.Name+" 开发文档"))
	b.WriteString(`      customCss: ["./src/styles/custom.css"],
`)
	if hasReference {
		b.WriteString(`      plugins: [
        starlightOpenAPI([
          {
            base: "api",
            schema: "./public/openapi.yaml",
            sidebar: { label: "API 接口", collapsed: false },
          },
        ]),
      ],
`)
	}
	fmt.Fprintf(&b, "      sidebar: [\n        %s\n      ],\n", sidebar)
	b.WriteString(`    }),
  ],
});
`)
	return []byte(b.String())
}

func renderStarlightIndex(site docSite, hasReference bool) []byte {
	description := strings.TrimSpace(site.Intro)
	if description == "" {
		description = "由 sf docs build 从 Schema 生成 Markdown，并通过 Astro Starlight 静态构建的文档站。"
	}
	tagline := strings.TrimSpace(site.Headline)
	if tagline == "" {
		tagline = "从 Schema 自动生成的完整开发文档"
	}
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "title: %s\n", jsonString(site.Name))
	fmt.Fprintf(&b, "description: %s\n", jsonString(description))
	b.WriteString("template: splash\n")
	b.WriteString("hero:\n")
	fmt.Fprintf(&b, "  tagline: %s\n", jsonString(tagline))
	if hasReference {
		b.WriteString("  actions:\n")
		actions := []struct{ text, link, variant string }{
			{"API 接口", "/api/", "primary"},
			{"服务拓扑", "/architecture/topology/", "secondary"},
			{"AI 上下文", "/ai-context/overview/", "minimal"},
		}
		if site.Reference.Public {
			actions = []struct{ text, link, variant string }{
				{"API 接口", "/api/", "primary"},
				{"错误目录", "/specs/error-catalog/", "secondary"},
			}
		}
		for _, action := range actions {
			fmt.Fprintf(&b, "    - text: %s\n      link: %s\n      variant: %s\n",
				jsonString(action.text), jsonString(action.link), action.variant)
		}
	}
	b.WriteString("---\n\n")
	b.WriteString("本站的 Markdown 页面由 `sf docs build` 从 Protobuf、SQL 迁移和拓扑声明生成，再由 Astro Starlight 构建为静态站点。\n")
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
