import React, { useState, useEffect } from "react";
import Markdown from "react-markdown";
import gfm from "remark-gfm";
import { api, image, stamp } from "./api";
import { FileText, ArrowUpRight, Search } from "lucide-react";
function citations() {
  return () => (tree) => {
    tree.children = tree.children.flatMap((node) => {
      if (!node.position) return [node];
      return [
        node,
        {
          type: "element",
          tagName: "cite",
          properties: { offset: node.position.start.offset },
          children: [],
        },
      ];
    });
  };
}
export function Reader(props) {
  const { info, page, space, open, go, refresh, notify } = props;
  return (
    <article className="page-container">
      <h1 className="doc-title">{page.title}</h1>
      <div className="doc-meta-line">
        <span className="tag">
          {info.schemas.find((schema) => schema.id === page.typeId)?.name ||
            "Wiki"}
        </span>

        {page.props?.applies_to_versions && (
          <span>·　适用版本：{page.props.applies_to_versions}</span>
        )}
        {info.canEdit && (
          <>
            更新于 {stamp(page.updated_at)}
            <button onClick={() => open({ kind: "编辑页面", item: page })}>
              编辑
            </button>
            <button
              onClick={async () => {
                if (!confirm("删除此页？")) return;
                try {
                  await api("wiki-pages/" + page.id, null, "DELETE");
                  go("overview");
                  refresh();
                } catch (error) {
                  notify(error.message);
                }
              }}
            >
              删除
            </button>
          </>
        )}
      </div>
      {
        <section className="doc-section markdown">
          <Markdown
            remarkPlugins={[gfm]}
            rehypePlugins={[citations()]}
            components={{
              cite: ({ node, children }) => {
                let offset = node.properties.offset;
                if (offset === undefined) return <cite>{children}</cite>;
                let index =
                  page.markdown_body
                    .slice(0, offset)
                    .trimStart()
                    .split(/\n[ \t]*\n(?:[ \t]*\n)*/).length - 1;
                const ref = page.source_refs?.[index];
                return ref ? (
                  <button
                    className="paragraph-ref"
                    onClick={() => open({ kind: "来源", docs: [ref] })}
                  >
                    原文 · {ref.split("#p")[1]}
                  </button>
                ) : null;
              },
              a: ({ href, children }) => {
                if (href === "#original" && page.source_refs?.length)
                  return (
                    <button
                      className="wikilink"
                      onClick={() =>
                        go("library", page.source_refs[0].split("@")[0])
                      }
                    >
                      {children}
                    </button>
                  );
                const entry = info.pages.find((item) => item.page_key === href);
                return entry ? (
                  <button
                    className="wikilink"
                    onClick={() => go("wiki", entry.id)}
                  >
                    {children}
                  </button>
                ) : (
                  <a href={href}>{children}</a>
                );
              },
            }}
          >
            {page.markdown_body || page.summary || ""}
          </Markdown>
        </section>
      }
    </article>
  );
}
export function Overview({
  groups,
  info,
  go,
  view,
  selected,
  page,
  open,
  settings,
  notify,
}) {
  const group = groups.find((item) => item.id === selected);
  return (
    <article className="wide-container">
      <div className="bar">
        <h1 className="doc-title">{group?.name || "Wiki 总览"}</h1>
        {page && (
          <button className="btn btn-outline" onClick={() => go("graph")}>
            关系图
          </button>
        )}
      </div>
      {!page && !info.canEdit ? (
        <div className="empty-box">暂无页面</div>
      ) : !page ? (
        <div className="empty-box">
          <h2>
            「{info.spaces.find((item) => item.id === info.id)?.name}」已创建
          </h2>
          <div className="bar">
            <button
              className="btn btn-primary"
              onClick={() => open({ kind: "新建页面" })}
            >
              新建页面
            </button>
            <button
              className="btn btn-outline"
              onClick={() => settings("数据源")}
            >
              添加数据源
            </button>
          </div>
        </div>
      ) : (
        (group ? [group] : groups).map((item) => (
          <section className="doc-section" key={item.id}>
            <h2>
              {item.name} · {item.items.length}
            </h2>
            {item.items.map((entry) => (
              <button
                key={entry.id}
                className="line"
                onClick={() => go("wiki", entry.id)}
              >
                <FileText size={15} />
                {entry.title}
                <ArrowUpRight size={15} className="push" />
              </button>
            ))}
          </section>
        ))
      )}
    </article>
  );
}
export function Ask({ info, space, go, notify }) {
  const [hits, setHits] = useState(null);
  async function submit(event) {
    event.preventDefault();
    const form = new FormData(event.currentTarget),
      query = form.get("query").trim(),
      version = form.get("version");
    try {
      if (space.demo) {
        setHits(
          info.pages.filter(
            (item) =>
              JSON.stringify(item)
                .toLowerCase()
                .includes(query.toLowerCase()) &&
              JSON.stringify(item.props || {}).includes(version),
          ),
        );
        return;
      }
      const result = await api("retrieval/search", {
        space_id: space.id,
        query,
        product_version: version,
        image_data: await image(form.get("image")),
        top_k: 30,
      });
      setHits(
        (result.hits || []).map((hit) => ({
          ...hit,
          id: info.pages.find((item) => item.page_key === hit.page_key)?.id,
        })),
      );
    } catch (error) {
      notify(error.message);
    }
  }
  return (
    <section className="page-container">
      <h1 className="doc-title">搜索或提问</h1>
      <form className="ask-box" onSubmit={submit}>
        <input
          className="ask-input"
          autoFocus
          name="query"
          placeholder="搜索当前空间…"
        />
        <div className="bar">
          <input name="version" className="input" placeholder="资料版本" />
          {!space.demo && (
            <input
              type="file"
              name="image"
              accept="image/png,image/jpeg,image/gif"
            />
          )}
          <button className="btn btn-primary">
            <Search size={14} />
            搜索
          </button>
        </div>
      </form>
      {hits?.map((item) => (
        <button
          className="line"
          key={item.id}
          onClick={() => go("wiki", item.id)}
        >
          {item.title}
          <small className="muted truncate">{item.snippet || item.group}</small>
        </button>
      ))}
      {hits?.length === 0 && <p>没有匹配的页面</p>}
    </section>
  );
}
