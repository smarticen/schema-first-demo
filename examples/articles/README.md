# 文章管理

[文章契约](proto/api/article/v1/article.proto) 定义了标题、发布状态、浏览量和发布时间。创建文章或修改标题时，标题不能为空。只改其他字段时，客户端可通过 `update_mask` 省略标题。

## 本地运行

安装 `sf` 后，在仓库根目录执行以下命令。默认生成 Go 服务、React 管理页和 SQLite 数据库。

```sh
sf verify --dir examples/articles --out ./out/articles
sf dev --dir examples/articles --out ./out/articles
```

打开 [文章管理](http://127.0.0.1:8000/)。`sf dev` 默认启用本机开发身份，按 Ctrl+C 停止。

## 切换到 Node.js

将 [sf.yaml](sf.yaml) 中的 `target: fullstack` 改为 `target: typescript`，沿用同一份契约。使用独立输出目录保留 Go 工程和本地数据。

```sh
sf verify --dir examples/articles --out ./out/articles-node
sf dev --dir examples/articles --out ./out/articles-node
```

修改字段时，在 [迁移目录](schema/sql/migrations/) 新增脚本，审查后运行 `sf migrate hash --dir examples/articles`。已有 Node.js 数据库需要单独应用对应的结构变更。
