package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"schema-first-demo/internal/codegen"
	"schema-first-demo/internal/dbsnapshot"
	"schema-first-demo/internal/plugin/sftopology"

	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v3"
)

func newDocsCmd() *cobra.Command {
	var dir, out, format string
	var public bool
	docs := &cobra.Command{Use: "docs", Short: "Build, preview or export product and engineering documentation"}
	build := &cobra.Command{Use: "build", Short: "Generate Markdown and build the Astro Starlight documentation site", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return buildDocs(dir, out, public) }}
	build.Flags().StringVarP(&dir, "dir", "d", ".", "project or schema source directory")
	build.Flags().StringVarP(&out, "out", "o", "", "dedicated output directory (default out/<name>-docs)")
	build.Flags().BoolVar(&public, "public", false, "publish public API/error docs and explicitly public Markdown pages (default out/<name>-public)")

	var expDir, expOut string
	var expPublic bool
	exp := &cobra.Command{Use: "export", Short: "Export a single-file offline Markdown product specification (no Node/Astro required)", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return exportDocs(expDir, expOut, format, expPublic) }}
	exp.Flags().StringVarP(&expDir, "dir", "d", ".", "project or schema source directory")
	exp.Flags().StringVarP(&expOut, "out", "o", "", "output file path (default out/<name>-prd.md)")
	exp.Flags().StringVar(&format, "format", "md", "export format (md)")
	exp.Flags().BoolVar(&expPublic, "public", false, "export public-only product/API view")

	docs.AddCommand(build, exp, newDocsServeCmd())
	return docs
}

func docsOutputDir(name string, public bool) string {
	suffix := "-docs"
	if public {
		suffix = "-public"
	}
	return filepath.Join("out", name+suffix)
}

func newDocsServeCmd() *cobra.Command {
	var dir, out string
	var public bool
	var port uint16
	serve := &cobra.Command{
		Use: "serve", Short: "Preview an existing documentation build on localhost", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			dest := out
			if dest == "" {
				cfg, err := LoadConfig(dir)
				if err != nil {
					return err
				}
				dest = docsOutputDir(cfg.Name, public)
			}
			index := filepath.Join(dest, "index.html")
			if !fileExists(index) {
				return fmt.Errorf("missing %s: run sf docs build first or specify --out", index)
			}
			listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
			if err != nil {
				return err
			}
			cmd.Printf("Previewing %s at http://%s/ (Ctrl+C to stop)\n", dest, listener.Addr())
			server := &http.Server{Handler: http.FileServer(http.Dir(dest)), ReadHeaderTimeout: 5 * time.Second}
			return server.Serve(listener)
		},
	}
	serve.Flags().StringVarP(&dir, "dir", "d", ".", "project or schema source directory")
	serve.Flags().StringVarP(&out, "out", "o", "", "built site directory (default out/<name>-docs)")
	serve.Flags().BoolVar(&public, "public", false, "preview out/<name>-public")
	serve.Flags().Uint16VarP(&port, "port", "p", 4321, "local HTTP port")
	return serve
}

// Generate Markdown pages from the API contract, topology and database
// metadata, build them with Astro Starlight, and embed the static result in
// the optional documentation server. The business server, live database and
// generated application are not inputs.
func buildDocs(dir, out string, public bool) error {
	root, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	cfg, err := LoadConfig(root)
	if err != nil {
		return err
	}
	if out == "" {
		out = docsOutputDir(cfg.Name, public)
	}
	dest, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	if dest == root {
		return fmt.Errorf("use a dedicated docs output directory")
	}
	tmp, err := os.MkdirTemp("", "sf-docs-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	site, err := readSite(root, cfg.Name, public)
	if err != nil {
		return err
	}
	hasAPI := dirExists(apiRoot(root))
	if hasAPI {
		ref, err := buildReference(root, tmp, cfg)
		if err != nil {
			return err
		}
		if public {
			ref = ref.publicView()
		}
		site.Reference = ref
	}
	if public && len(site.Pages) == 0 && (site.Reference == nil || len(site.Reference.pagesForSite(site)) == 0) {
		return fmt.Errorf("no public pages or API reference available to publish")
	}
	return site.write(tmp, dest)
}

type reference struct {
	API             map[string]any
	DB              *dbsnapshot.Schema
	Graph           *sftopology.Graph
	Mermaid         string
	C4              string
	Docs            *richDocs
	Public          bool
	GoHTTP          bool
	TransactionRPCs map[string]bool
}

func (ref *reference) publicView() *reference {
	pub := &reference{
		API:    ref.API,
		Public: true,
		GoHTTP: ref.GoHTTP,
	}
	if ref.Docs != nil {
		d := &richDocs{
			Errors: ref.Docs.Errors,
		}
		// Match only published OpenAPI schema identities. Do not include
		// internal contracts, database column names or private rule bodies.
		d.Models = make(map[string][]richField)
		for name := range anyMap(anyMap(ref.API["components"])["schemas"]) {
			for _, f := range ref.Docs.Models[name] {
				d.Models[name] = append(d.Models[name], richField{Name: f.Name, JSONName: f.JSONName, Required: f.Required, Constraints: f.Constraints})
			}
		}
		for _, svc := range ref.Docs.Services {
			if !svc.Internal {
				d.Services = append(d.Services, svc)
			}
		}
		pub.Docs = d
	}
	return pub
}

func buildReference(root, tmp string, cfg *ProjectConfig) (*reference, error) {
	ref := &reference{GoHTTP: cfg.plan().GoModule()}
	var hasTransactions bool
	if ref.GoHTTP {
		binding, err := codegen.ReadBindings(root)
		if err != nil {
			return nil, err
		}
		hasTransactions = binding != nil && binding.TransactionEffect != ""
	}
	if isSchemaOnlyDir(root) {
		project := filepath.Join(tmp, "project")
		if err := materializeSchemaDir(root, project, cfg); err != nil {
			return nil, err
		}
		root = project
	} else if err := prepareModelWorkspace(root, cfg, buildToolEnv()); err != nil {
		return nil, err
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	plan := fmt.Sprintf(`version: v2
managed:
  enabled: true
  override:
    - file_option: go_package_prefix
      value: generated.local/api
plugins:
  - local: protoc-gen-openapi
    out: .
    strategy: all
    opt: [fq_schema_naming=true, default_response=false]
  - local: [%q, "_plugin", "topology"]
    opt: [default_language=%s, reference=true]
    out: .
    strategy: all
`, filepath.ToSlash(exe), strings.ToLower(strings.TrimPrefix(cfg.language().String(), "TARGET_LANGUAGE_")))
	env := buildToolEnv()
	// Include project configuration for the reference and keep dependencies
	// out of FileToGenerate. Buf requires file paths for multi-module inputs.
	args := []string{"generate", ".", "--template", plan, "--output", tmp}
	for _, dir := range []string{standardProto.api, standardProto.conf} {
		if dir == standardProto.conf && !dirExists(filepath.Join(root, dir)) {
			continue
		}
		start := len(args)
		err := fs.WalkDir(os.DirFS(root), dir, func(name string, entry fs.DirEntry, err error) error {
			if err == nil && entry.Type().IsRegular() && strings.HasSuffix(name, ".proto") {
				args = append(args, "--path", name)
			}
			return err
		})
		if err != nil {
			return nil, err
		}
		if dir == standardProto.api && len(args) == start {
			return nil, fmt.Errorf("no .proto inputs in %s", dir)
		}
	}
	if err := runCmd(root, env, "buf", args...); err != nil {
		return nil, err
	}
	spec, err := os.ReadFile(filepath.Join(tmp, "openapi.yaml"))
	if err != nil {
		return nil, err
	}
	var api map[string]any
	if err := yaml.Unmarshal(spec, &api); err != nil {
		return nil, err
	}
	graphRaw, err := os.ReadFile(filepath.Join(tmp, "topology.json"))
	if err != nil {
		return nil, err
	}
	var graph sftopology.Graph
	if err := json.Unmarshal(graphRaw, &graph); err != nil {
		return nil, err
	}
	ref.API, ref.Graph = api, &graph
	if raw, err := os.ReadFile(filepath.Join(tmp, "topology.mmd")); err == nil {
		ref.Mermaid = string(raw)
	}
	if raw, err := os.ReadFile(filepath.Join(tmp, "topology.c4")); err == nil {
		ref.C4 = string(raw)
	}
	if migrations := cfg.migrationDir(root); dirExists(migrations) {
		_, meta, err := inspectHistory(migrations, cfg)
		if err != nil {
			return nil, err
		}
		var schema dbsnapshot.Schema
		if err = json.Unmarshal(meta, &schema); err != nil {
			return nil, err
		}
		ref.DB = &schema
	}
	raw, err := os.ReadFile(filepath.Join(tmp, "reference.json"))
	if err != nil {
		return nil, err
	}
	ref.Docs = new(richDocs)
	if err := json.Unmarshal(raw, ref.Docs); err != nil {
		return nil, err
	}
	// Only execution claims need a backend plan. The topology request also
	// includes configuration files, so select the same API roots as lint.
	if hasTransactions || len(ref.Docs.Operations) > 0 {
		fds, err := compileDescriptors(root, env, filepath.Join(tmp, "api.binpb"))
		if err != nil {
			return nil, err
		}
		app, err := prepareApplication(root, cfg, fds)
		if err != nil {
			return nil, err
		}
		ref.Docs.Operations = app.Arch.InputOperations()
		if app.goApp != nil {
			ref.TransactionRPCs = app.goApp.TransactionRPCs
		}
	}
	return ref, nil
}

type docPage struct {
	Slug, Group, Title, Summary string
	Public                      bool
	Markdown                    string `yaml:"-"`
	Badge                       string `yaml:"-"`
	BadgeVariant                string `yaml:"-"`
}

type docOverview struct {
	Positioning string   `yaml:"positioning"`
	PainPoints  []string `yaml:"pain_points"`
	Principles  []string `yaml:"principles"`
}

type docPersona struct {
	Name        string   `yaml:"name"`
	Role        string   `yaml:"role"`
	Description string   `yaml:"description"`
	Permissions []string `yaml:"permissions"`
}

type docConcept struct {
	Term        string `yaml:"term"`
	Description string `yaml:"description"`
}

type docModule struct {
	ID         string       `yaml:"id"`
	Name       string       `yaml:"name"`
	Phase      string       `yaml:"phase"`
	Summary    string       `yaml:"summary"`
	Domains    []string     `yaml:"domains"`
	Services   []string     `yaml:"services"`
	Concepts   []docConcept `yaml:"concepts"`
	Invariants []string     `yaml:"invariants"`
}

type docWorkflowStep struct {
	Actor  string `yaml:"actor"`
	Target string `yaml:"target"`
	Action string `yaml:"action"`
	RPC    string `yaml:"rpc"`
	Event  string `yaml:"event"`
}

type docWorkflow struct {
	ID          string            `yaml:"id"`
	Title       string            `yaml:"title"`
	Description string            `yaml:"description"`
	Steps       []docWorkflowStep `yaml:"steps"`
}

type docAcceptance struct {
	ID       string `yaml:"id"`
	Phase    string `yaml:"phase"`
	Scenario string `yaml:"scenario"`
	Expected string `yaml:"expected"`
	TestRef  string `yaml:"test_ref"`
}

type docSite struct {
	Name, Headline, Intro string
	Overview              *docOverview    `yaml:"overview"`
	Personas              []docPersona    `yaml:"personas"`
	Modules               []docModule     `yaml:"modules"`
	Workflows             []docWorkflow   `yaml:"workflows"`
	Acceptance            []docAcceptance `yaml:"acceptance"`
	Pages                 []docPage
	Reference             *reference `yaml:"-"`
}

// validDocSlug accepts one or more lowercase path segments, matching the
// existing name rules while allowing grouped pages such as services/todo.
func validDocSlug(slug string) bool {
	if slug == "" || strings.HasPrefix(slug, "/") || strings.HasSuffix(slug, "/") {
		return false
	}
	for _, seg := range strings.Split(slug, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
		if !codegen.ValidIdentifier(strings.ReplaceAll(seg, "-", "_")) {
			return false
		}
	}
	return true
}

func readSite(root, name string, public bool) (docSite, error) {
	site := docSite{Name: name}
	dir := filepath.Join(root, "docs")
	config := filepath.Join(dir, "site.yaml")
	if !fileExists(config) {
		return site, nil
	}
	raw, err := os.ReadFile(config)
	if err != nil {
		return site, err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	decoder.KnownFields(true)
	if err := decoder.Decode(&site); err != nil {
		return site, err
	}
	if site.Name == "" {
		site.Name = name
	}
	pages := site.Pages
	site.Pages = nil
	seen := map[string]bool{"index": true}
	for _, p := range pages {
		if public && !p.Public {
			continue
		}
		if !validDocSlug(p.Slug) || seen[p.Slug] || p.Title == "" {
			return site, fmt.Errorf("invalid or duplicate docs page %q", p.Slug)
		}
		seen[p.Slug] = true
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p.Slug)+".md"))
		if err != nil {
			return site, err
		}
		p.Markdown = string(raw)
		site.Pages = append(site.Pages, p)
	}
	return site, nil
}

// stripLeadingH1 removes the generator's markdown title because Starlight
// already renders the title from front matter metadata.
func stripLeadingH1(md string) string {
	md = strings.TrimLeft(md, "\n")
	if !strings.HasPrefix(md, "# ") {
		return md
	}
	i := strings.IndexByte(md, '\n')
	if i < 0 {
		return ""
	}
	return strings.TrimLeft(md[i+1:], "\n")
}

func (ref *reference) pagesForSite(site docSite) []docPage {
	var out []docPage
	add := func(slug, group, title, summary, md, badge, badgeVariant string) {
		out = append(out, docPage{
			Slug:         slug,
			Group:        group,
			Title:        title,
			Summary:      summary,
			Markdown:     stripLeadingH1(md),
			Badge:        badge,
			BadgeVariant: badgeVariant,
		})
	}
	const (
		groupProduct = "产品规格"
		groupRef     = "开发参考"
		groupArch    = "架构"
		groupSvc     = "服务"
		groupGov     = "治理"
		groupDB      = "数据库"
		groupAICtx   = "AI 上下文"
	)

	if ref.Public {
		add("reference/models", groupRef, "数据模型", "公开接口使用的消息模式与字段", ref.modelsMarkdown(), "", "")
		if ref.Docs != nil {
			add("specs/error-catalog", groupGov, "错误目录", "错误码、HTTP 状态与 i18n key", ref.Docs.errorMarkdown(), "", "")
		}
		return out
	}

	if ref.Docs != nil {
		if len(ref.Docs.Operations) != 0 {
			add("product/operations", groupProduct, "操作与视图", "查询投影、写后失效范围与交付复核", ref.Docs.operationMarkdown(), "", "")
		}
		add("product/overview", groupProduct, "产品概览与模块全景", "产品定位、领域模块与目标角色", ref.productOverviewMarkdown(site), "", "")
		for _, mod := range site.Modules {
			slugID := strings.ReplaceAll(strings.ToLower(mod.ID), "_", "-")
			if slugID == "" {
				continue
			}
			slug := "product/module-" + slugID
			add(slug, groupProduct, mod.Name, mod.Summary, ref.moduleMarkdown(mod), "", "")
		}
		if len(site.Workflows) > 0 {
			add("product/workflows", groupProduct, "关键业务流程", "自动生成的 Mermaid 时序图", ref.workflowsMarkdown(site), "", "")
		}
		if len(site.Acceptance) > 0 {
			add("product/acceptance", groupProduct, "验收场景矩阵", "关键验收操作与预期结果", ref.acceptanceMarkdown(site), "", "")
		}
	}

	add("reference/models", groupRef, "数据模型", "接口使用的消息模式与字段", ref.modelsMarkdown(), "", "")
	add("architecture/topology", groupArch, "架构拓扑", "从 Protobuf 契约生成的交互式 LikeC4 架构图", ref.architectureMarkdown(), "", "")
	if ref.Docs != nil {
		for _, svc := range ref.Docs.Services {
			slug := "services/" + svc.Slug
			add(slug, groupSvc, svc.Name, svc.Summary, serviceMarkdown(svc), "", "")
		}
		add("specs/rbac-matrix", groupGov, "RBAC 与策略矩阵", "鉴权、缓存、限流、幂等、审计与事务声明", ref.policyMarkdown(), "", "")
		add("specs/error-catalog", groupGov, "错误目录", "错误码、HTTP 状态与 i18n key", ref.Docs.errorMarkdown(), "", "")
		add("specs/event-catalog", groupGov, "领域事件目录", "事件生产者与消费者", ref.Docs.eventMarkdown(), "", "")
		add("specs/config-reference", groupGov, "配置参考", "配置 Proto 字段说明", ref.Docs.configMarkdown(), "", "")
		add("specs/pii-inventory", groupGov, "PII 数据治理清单", "标记为 PII 的字段与脱敏策略", ref.Docs.piiMarkdown(), "", "")
	}
	if ref.DB != nil && len(ref.DB.Tables) > 0 {
		tables := append([]dbsnapshot.Table(nil), ref.DB.Tables...)
		for i := range tables {
			for j := i + 1; j < len(tables); j++ {
				if tables[j].Name < tables[i].Name {
					tables[i], tables[j] = tables[j], tables[i]
				}
			}
		}
		add("database/overview", groupDB, "数据库总览", "迁移回放后的数据库表、关系 ER 图与结构", ref.databaseMarkdown(func(name string) string {
			return "[" + name + "](/database/" + name + "/)"
		}), "", "")
		for _, t := range tables {
			var relations []dbsnapshot.Relation
			if ref.DB.Relations != nil {
				for _, r := range ref.DB.Relations {
					if r.Table == t.Name {
						relations = append(relations, r)
					}
				}
			}
			slug := "database/" + t.Name
			add(slug, groupDB, t.Name+" 表", "数据表结构与索引", tableMarkdown(t, relations), "", "")
		}
	} else {
		add("database/overview", groupDB, "数据库总览", "迁移回放后的数据库表与结构", ref.databaseMarkdown(func(name string) string { return name }), "", "")
	}
	if ref.Docs != nil {
		add("ai-context/overview", groupAICtx, "AI 上下文索引", "按服务索引的 AI 上下文包与可复用清单", ref.Docs.aiIndexMarkdown(), "", "")
		for _, svc := range ref.Docs.Services {
			slug := "ai-context/" + svc.Slug
			add(slug, groupAICtx, svc.Name+" · AI 上下文", "服务职责、可编辑范围与实现约束", aiContextMarkdown(svc), "", "")
		}
	}
	return out
}

func (site docSite) write(tmp, dest string) error {
	var pages []docPage
	pages = append(pages, site.Pages...)
	if site.Reference != nil {
		pages = append(pages, site.Reference.pagesForSite(site)...)
	}
	seen := map[string]bool{"index": true}
	for _, p := range pages {
		if !validDocSlug(p.Slug) || seen[p.Slug] {
			return fmt.Errorf("invalid or duplicate docs page %q", p.Slug)
		}
		seen[p.Slug] = true
		if p.Title == "" {
			return fmt.Errorf("docs page %q has no title", p.Slug)
		}
	}

	var openapi []byte
	if site.Reference != nil {
		raw, err := os.ReadFile(filepath.Join(tmp, "openapi.yaml"))
		if err != nil {
			return err
		}
		openapi = raw
	}
	siteDir := filepath.Join(tmp, "site")
	if err := writeStarlightProject(siteDir, site, pages, openapi); err != nil {
		return err
	}
	env := buildToolEnv()
	fmt.Printf("Building documentation site with Astro Starlight (%d Markdown pages)...\n", len(pages)+1)
	if err := runPnpm(siteDir, env, "install", "--prefer-offline", "--ignore-scripts"); err != nil {
		return err
	}
	if site.Reference != nil && strings.TrimSpace(site.Reference.C4) != "" {
		fmt.Println("Building LikeC4 architecture views...")
		if err := runPnpm(siteDir, env, "exec", "likec4", "build",
			"--use-hash-history", "--base", "/likec4/",
			"--title", site.Name+" 架构图",
			"--output", "public/likec4",
			"likec4"); err != nil {
			return err
		}
	}
	if err := runPnpm(siteDir, env, "run", "build"); err != nil {
		return err
	}
	dist := filepath.Join(siteDir, "dist")
	if !dirExists(dist) {
		return fmt.Errorf("astro build did not produce %s", dist)
	}

	serverDir := filepath.Join(tmp, "server")
	if err := copyDirRecursive(dist, filepath.Join(serverDir, "dist")); err != nil {
		return err
	}
	if err := copyEmbeddedOnce("docs/server.go.txt", filepath.Join(serverDir, "main.go")); err != nil {
		return err
	}
	binaryTmp := filepath.Join(tmp, exeName("docs"))
	if err := runCmd(serverDir, env, "go", "build", "-trimpath", "-o", binaryTmp, "main.go"); err != nil {
		return err
	}

	if entries, err := os.ReadDir(dest); err == nil && len(entries) > 0 {
		if !fileExists(filepath.Join(dest, docsOutputMarker)) {
			return fmt.Errorf("docs output %s is not empty and was not generated by sf docs: choose a clean --out directory", dest)
		}
		for _, entry := range entries {
			if err := os.RemoveAll(filepath.Join(dest, entry.Name())); err != nil {
				return err
			}
		}
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	if err := copyDirRecursive(dist, dest); err != nil {
		return err
	}
	binary, err := os.ReadFile(binaryTmp)
	if err != nil {
		return err
	}
	binaryDest := filepath.Join(dest, exeName("docs"))
	if err := os.WriteFile(binaryDest, binary, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dest, docsOutputMarker), []byte("generated by sf docs build\n"), 0o644); err != nil {
		return err
	}
	fmt.Printf("Documentation site: %s (%d Markdown pages, Astro Starlight)\n", dest, len(pages)+1)
	return nil
}
