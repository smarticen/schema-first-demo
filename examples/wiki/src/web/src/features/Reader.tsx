import { useMutation } from "@connectrpc/connect-query";
import { WikiPageList } from "@gen/pages/WikiPage";
import {
  createWikiPage,
  deleteWikiPage,
  updateWikiPage,
  spaceGraph,
} from "@gen/wiki/v1/wiki-WikiService_connectquery";
import { createSource } from "@gen/source/v1/source-SourceService_connectquery";
import { searchKnowledge } from "@gen/retrieval/v1/retrieval-RetrievalService_connectquery";
import type { Root, RootContent } from "hast";
import { message, type WorkspaceProps } from "../app/workspace";
import { ConfirmDelete } from "../components/ConfirmDelete";
import Markdown from "react-markdown";
import gfm from "remark-gfm";
import { searchInput, stamp } from "../data/api";
import { FileText, ArrowUpRight, Search } from "lucide-react";
function citations() {
  return (tree: Root) => {
    tree.children = tree.children.flatMap<RootContent>((node) => {
      const offset = node.position?.start.offset;
      if (offset === undefined) return [node];
      return [
        node,
        {
          type: "element",
          tagName: "cite",
          properties: { dataParagraphStart: offset },
          children: [],
        },
      ];
    });
  };
}
export function Reader({
  info,
  page,
  open,
  edit,
  go,
  refresh,
  notify,
}: WorkspaceProps & { page: NonNullable<WorkspaceProps["page"]> }) {
  const remove = useMutation(deleteWikiPage, {
    onError: (error) => notify(message(error)),
    onSuccess() {
      go("overview");
      refresh();
    },
  });
  return (
    <article className="page-container">
      <h1 className="doc-title">{page.title}</h1>
      <div className="doc-meta-line">
        <span className="tag">
          {info.schemas.find((schema) => schema.id === page.typeId)?.title ||
            "Wiki"}
        </span>
        更新于 {stamp(page.updatedAt)}
        {info.can(updateWikiPage) && (
          <button onClick={() => edit("WikiPage", page.id)}>编辑</button>
        )}
        {info.can(deleteWikiPage) && (
          <ConfirmDelete
            name={page.title}
            disabled={remove.isPending}
            onDelete={() => remove.mutate({ id: page.id })}
          />
        )}
      </div>
      <section className="doc-section markdown">
        <Markdown
          remarkPlugins={[gfm]}
          rehypePlugins={[citations]}
          components={{
            cite: ({ node, children }) => {
              const offset = node?.properties.dataParagraphStart;
              if (typeof offset !== "number") return <cite>{children}</cite>;
              const index =
                page.markdownBody
                  .slice(0, offset)
                  .trimStart()
                  .split(/\n[ \t]*\n(?:[ \t]*\n)*/).length - 1;
              const ref = page.sourceRefs[index];
              return ref ? (
                <button
                  className="paragraph-ref"
                  onClick={() => open({ kind: "来源", docs: [ref] })}
                >
                  原文{ref.includes("#p") && " · " + ref.split("#p")[1]}
                </button>
              ) : null;
            },
            a: ({ href, children }) => {
              const original = page.sourceRefs[0]?.split("@")[0];
              if (href === "#original" && original)
                return (
                  <button
                    className="wikilink"
                    onClick={() => go("library", original)}
                  >
                    {children}
                  </button>
                );
              const entry = info.pages.find((item) => item.pageKey === href);
              return entry ? (
                <button
                  className="wikilink"
                  onClick={() => go("WikiPage", entry.id)}
                >
                  {children}
                </button>
              ) : (
                <a href={href}>{children}</a>
              );
            },
          }}
        >
          {page.markdownBody || page.summary || ""}
        </Markdown>
      </section>
    </article>
  );
}
export function Overview({
  groups,
  info,
  go,
  selected,
  page,
  edit,
}: WorkspaceProps) {
  const group = groups.find((item) => item.id === selected);
  return (
    <article className="wide-container">
      <div className="bar">
        <h1 className="doc-title">{group?.name || "Wiki 总览"}</h1>
        {page && info.can(spaceGraph) && (
          <button className="btn btn-outline" onClick={() => go("graph")}>
            关系图
          </button>
        )}
      </div>
      {!page && !info.can(createWikiPage) ? (
        <div className="empty-box">暂无页面</div>
      ) : !page ? (
        <div className="empty-box">
          <h2>
            「{info.spaces.find((item) => item.id === info.id)?.name}」已创建
          </h2>
          <div className="bar">
            <button
              className="btn btn-primary"
              onClick={() => edit("WikiPage")}
            >
              新建页面
            </button>
            {info.can(createSource) && (
              <button
                className="btn btn-outline"
                onClick={() => edit("Source")}
              >
                添加数据源
              </button>
            )}
          </div>
        </div>
      ) : (
        (group ? [group] : groups).map((item) => (
          <section className="doc-section" key={item.id}>
            <h2>
              {item.name} · {item.items.length}
            </h2>
            <WikiPageList
              items={item.items}
              className="list-none p-0"
              itemClassName="block"
              renderItem={(entry) => (
                <button
                  className="line"
                  onClick={() => go("WikiPage", entry.id)}
                >
                  <FileText size={15} />
                  {entry.title}
                  <ArrowUpRight size={15} className="ml-auto shrink-0" />
                </button>
              )}
            />
          </section>
        ))
      )}
    </article>
  );
}
export function Ask({ info, space, go, notify }: WorkspaceProps) {
  const search = useMutation(searchKnowledge, {
    onError: (error) => notify(message(error)),
  });
  const hits = search.data?.hits;
  return (
    <section className="page-container">
      <h1 className="doc-title">搜索或提问</h1>
      <form
        className="ask-box flex-wrap"
        onSubmit={async (event) => {
          event.preventDefault();
          const form = new FormData(event.currentTarget);
          try {
            search.mutate(await searchInput(space.id, form));
          } catch (error) {
            notify(message(error));
          }
        }}
      >
        <input
          className="ask-input"
          autoFocus
          name="query"
          placeholder="搜索当前空间…"
        />
        <div className="flex min-w-0 flex-wrap items-center gap-3 max-sm:w-full">
          <input
            name="version"
            className="input max-w-32"
            placeholder="资料版本"
          />
          <input
            type="file"
            aria-label="搜索图片"
            className="w-36 max-w-full"
            name="image"
            accept="image/png,image/jpeg,image/gif"
          />
          <button className="btn btn-primary" disabled={search.isPending}>
            <Search size={14} />
            搜索
          </button>
        </div>
      </form>
      {hits?.map((hit) => {
        const page = info.pages.find((item) => item.pageKey === hit.pageKey);
        return (
          <button
            className="line"
            key={hit.pageKey}
            disabled={!page}
            onClick={() => page && go("WikiPage", page.id)}
          >
            {hit.title}
            <small className="muted truncate">
              {hit.snippet || hit.anchor}
            </small>
          </button>
        );
      })}
      {hits?.length === 0 && <p>没有匹配的页面</p>}
    </section>
  );
}
