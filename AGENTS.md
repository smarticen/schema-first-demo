# Schema-First Framework CLI (`sf`) — Constitution (`AGENTS.md`)

> 本仓库是 **零运行时锁定的 Schema-First 框架与 Layout 工具**，全部基于成熟开源生态组合而成。

## 核心原则

1. **零自研运行时锁定**：生成的项目只依赖成熟开源库（`connectrpc.com/connect/v2`、`connectrpc.com/vanguard`、`connectrpc.com/otelconnect`、`buf.build/go/protovalidate`、`github.com/rs/cors`、`github.com/hashicorp/golang-lru/v2`、`golang.org/x/time/rate`、`golang.org/x/sync/singleflight`、`modernc.org/sqlite`、`@connectrpc/connect-query`、`@bufbuild/protovalidate`、`astro`、`starlight-openapi`、`astro-mermaid`、`likec4`、Docker/Compose、Kubernetes/Kustomize），**严禁**要求业务项目 `replace` 本仓库或依赖自定义运行时包。
2. **不造轮子**：框架本身使用 `github.com/spf13/cobra`、`golang.org/x/sync/errgroup`、`go.yaml.in/yaml/v3`，跨 Schema DDL 校验直接复用 `modernc.org/sqlite`（严禁手写正则 SQL 解析器）。
3. **单二进制 multicall**：`sf` 内嵌 `proto/`、`templates/`（含可组合 `presets/`、`modules/`、`deploy/`）以及 `_plugin go|ts|docs` 三个生成器；升级只需更新 `sf` 并在目标项目运行 `sf generate`。
4. **独立验收样本**：`examples/commerce` 与 `examples/helpdesk` 必须保持 100% 独立（无 `replace => ../..`，无 `@sf/runtime`），可随时拷走单独建库。
5. **严禁自研 DSL**：所有契约、配置、治理与部署元数据全部使用原生 Protobuf + SQL + 标准 YAML/JSON（`template.yaml`、`sf.yaml`、Dockerfile、Compose、Kustomize），确保 AI 与开发者零额外学习成本。
