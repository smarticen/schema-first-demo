import { Members } from "./Accounts";
import Blueprints from "./Blueprints";
import React, { useEffect, useState } from "react";
import { api, image, stamp } from "./api";
const tabs = [
  "数据源",
  "页面蓝图",
  "自动更新",
  "Agent 接入",
  "空间成员",
  "基本信息",
];
export function Preferences({
  info,
  space,
  tab,
  settings,
  open,
  notify,
  refresh,
  switchSpace,
}) {
  const base = "spaces/" + space.id;
  async function action(path, body, method) {
    try {
      const result = await api(path, body, method);
      notify(
        result.state === "failed"
          ? "更新失败"
          : result.state === "running"
            ? "正在更新"
            : "操作完成",
      );
      refresh();
      return result;
    } catch (error) {
      notify(error.message);
    }
  }
  function remove(path) {
    if (confirm("确定删除？")) action(path, undefined, "DELETE");
  }
  return (
    <section className="wide-container stack">
      <h1>空间设置</h1>
      <div role="tablist">
        {tabs
          .filter((label) => info.manage || label === "空间成员")
          .map((name) => (
            <button
              role="tab"
              aria-selected={tab === name}
              key={name}
              onClick={() => settings(name)}
            >
              {name}
            </button>
          ))}
      </div>
      <>
        {tab === "数据源" && (
          <>
            <div className="bar">
              <h2>数据源 · {info.sources.length}</h2>
              <button
                className="btn btn-primary"
                onClick={() => open({ kind: "添加数据源" })}
              >
                添加数据源
              </button>
            </div>
            {info.sources.map((item) => (
              <div key={item.id} className="panel stack">
                <strong>{item.name}</strong>
                <small>{item.sync_cursor || "未同步"}</small>
                <div className="row">
                  <button
                    className="btn btn-outline"
                    onClick={() => open({ kind: "编辑来源", item })}
                  >
                    编辑
                  </button>
                  <button
                    className="btn btn-outline"
                    onClick={() => action("sources/" + item.id + "/sync", {})}
                  >
                    同步
                  </button>
                  {item.sync_cursor && (
                    <button
                      className="btn btn-outline"
                      onClick={() => open({ kind: "来源", docs: [item.id] })}
                    >
                      原文与附件
                    </button>
                  )}
                  <button
                    className="btn btn-danger"
                    onClick={() => remove("sources/" + item.id)}
                  >
                    删除
                  </button>
                </div>
              </div>
            ))}
          </>
        )}
        {tab === "页面蓝图" && (
          <Blueprints
            notify={notify}
            info={info}
            refresh={refresh}
            remove={remove}
          />
        )}
        {tab === "自动更新" && (
          <>
            <div className="row">
              <button
                className="btn btn-primary"
                onClick={() => action(base + "/refresh", {})}
              >
                立即更新
              </button>
              <button
                className="btn btn-outline"
                onClick={() =>
                  action(base + "/refresh", { full_rebuild: true })
                }
              >
                全量重建
              </button>
            </div>
            <h2>更新记录</h2>
            {info.runs.map((run) => (
              <div className="panel stack" key={run.id}>
                <div>
                  {stamp(run.started_at)} · {run.state} ·{" "}
                  {run.changed_count || 0} 页
                </div>
                {run.error_summary}
                {!!run.failed_count && (
                  <button
                    className="btn btn-outline"
                    onClick={() =>
                      action("refresh-runs/" + run.id + "/retry", {})
                    }
                  >
                    重试失败项
                  </button>
                )}
              </div>
            ))}
          </>
        )}
        {tab === "空间成员" && <Members {...{ info, open, notify, refresh }} />}
        {tab === "Agent 接入" && (
          <div className="row">
            <button
              className="btn btn-primary"
              onClick={() => open({ kind: "创建只读凭证" })}
            >
              创建只读凭证
            </button>
            <a href="/mcp/tools" target="_blank" rel="noreferrer">
              工具目录 ↗
            </a>
          </div>
        )}
        {tab === "基本信息" && (
          <div className="panel stack">
            <h2>{space.name}</h2>
            <div>{space.description}</div>定时更新 ·{" "}
            {space.refresh_schedule || "manual"}
            <div className="row">
              <button
                className="btn btn-outline"
                onClick={() => open({ kind: "编辑空间", item: space })}
              >
                编辑空间
              </button>
              <button
                className="btn btn-danger"
                onClick={async () => {
                  if (
                    confirm("删除当前空间？") &&
                    (await action(base, undefined, "DELETE"))
                  )
                    switchSpace("");
                }}
              >
                删除空间
              </button>
            </div>
          </div>
        )}
      </>
    </section>
  );
}
function Source({ doc, space, info, go, page }) {
  const [detail, set] = useState(null);
  const [key, anchor] = String(doc).split("#");
  const source = info.sources.find((entry) => entry.id === key.split("@")[0]);
  useEffect(() => {
    if (typeof doc === "string") read("sources");
  }, [doc]);
  const original = info.libraryDocs?.find(
    (item) => item.id === (source?.config?.document_id || key.split("@")[0]),
  );
  const figure = page?.markdown_body?.match(
    /\]\((\/field\/[a-z]+-\d+\.svg)\)/,
  )?.[1];
  async function read(type) {
    const [id, version] = key.split("@");
    try {
      const result = await api(
        "retrieval/" +
          type +
          "/" +
          encodeURIComponent(id) +
          "?space_id=" +
          space.id +
          "&version=" +
          encodeURIComponent(version || "") +
          (type === "sources" && anchor
            ? "&anchor=" + encodeURIComponent(anchor)
            : ""),
      );
      if (type === "files") location.assign(result.download_url);
      else set(result);
    } catch (error) {
      set({ content: error.message });
    }
  }
  return typeof doc === "string" ? (
    <div className="stack">
      <strong>{original?.title || source?.name || key}</strong>
      {original && (
        <button
          className="btn btn-primary"
          onClick={() => go("library", original.id)}
        >
          打开文档库原稿
        </button>
      )}
      <div className="row">
        {[
          ["sources", "原文"],
          ["files", "下载"],
          ["assets", "配图"],
        ].map(([key, label]) => (
          <button
            className="btn btn-outline"
            key={key}
            onClick={() =>
              key === "assets" && figure
                ? set({ signed_url: figure })
                : read(key)
            }
          >
            {label}
          </button>
        ))}
      </div>
      <div style={{ whiteSpace: "pre-wrap" }}>{detail?.content}</div>
      {detail?.signed_url && <img src={detail.signed_url} alt="来源配图" />}
    </div>
  ) : (
    <div className="panel stack">
      <strong>{doc.title}</strong>
      <small>
        {doc.sourceName} · {doc.anchor}
      </small>
      {doc.excerpt}
    </div>
  );
}
export function Editor({
  page,
  notify,
  dialog,
  space,
  info,
  open,
  refresh,
  switchSpace,
  go,
}) {
  const { kind, item } = dialog,
    [error, fail] = useState(""),
    [secret, show] = useState(""),
    [busy, wait] = useState(false);
  const base = "spaces/" + space.id;
  const source = ["添加数据源", "编辑来源"].includes(kind);
  const fields = {
    新建空间: ["name", "slug", "description", "refresh_schedule"],
    编辑空间: ["name", "description", "refresh_schedule"],
    新建页面: ["title", "page_key", "summary", "markdown_body", "source_refs"],
    编辑页面: ["title", "summary", "markdown_body", "source_refs"],
    邀请成员: ["email"],
    接受邀请: ["token"],
    创建只读凭证: ["label"],
  }[kind] || ["name", "url", "version", "content", "fields"];
  const labels = {
    name: "名称",
    slug: "空间标识",
    description: "描述",
    refresh_schedule: "更新周期 (Cron / manual)",
    title: "标题",
    page_key: "页面键",
    summary: "摘要",
    markdown_body: "Markdown 正文",
    source_refs: "原稿",
    email: "邮箱",
    token: "邀请码",
    label: "凭证名称",
    url: "原文地址",
    version: "资料版本",
    content: "正文",
    fields: "属性 JSON",
  };
  async function save(event) {
    event.preventDefault();
    wait(true);
    const form = new FormData(event.currentTarget);
    const data = Object.fromEntries(form);
    try {
      if (kind === "新建空间") switchSpace((await api("spaces", data)).id);
      else if (kind === "编辑空间")
        await api(
          base + "?update_mask=name,description,refresh_schedule",
          { ...data, id: item.id, version: item.version },
          "PUT",
        );
      else if (kind.includes("页面")) {
        const saved = await api(
          item
            ? "wiki-pages/" +
                item.id +
                "?update_mask=title,summary,markdown_body,source_refs"
            : "wiki-pages",
          {
            ...data,
            id: item?.id,
            version: item?.version,
            space_id: space.id,
            source_refs: form.getAll("source_refs"),
          },
          item ? "PUT" : "POST",
        );
        go("wiki", saved.id);
      } else if (source) {
        const config = {
          ...JSON.parse(data.fields || "{}"),
          content: data.content,
          schema_id: data.schema_id,
          url: data.url,
          version: data.version,
          asset: (await image(data.asset)) || item?.config?.asset || "",
        };
        await api(
          item ? "sources/" + item.id + "?update_mask=name,config" : "sources",
          {
            id: item?.id,
            name: data.name,
            space_id: space.id,
            source_type: item?.source_type || "markdown",
            config,
          },
          item ? "PUT" : "POST",
        );
      } else if (kind === "接受邀请")
        switchSpace((await api("invitations/accept", data)).space_id);
      else {
        const result =
          kind === "邀请成员"
            ? await api(base + "/invitations", data)
            : await api(base + "/agent-tokens", {
                ...data,
                scopes: ["wiki:read", "retrieval:read"],
              });
        refresh();
        if (kind === "邀请成员") {
          open(null);
          notify("邀请邮件已发送");
          return;
        }
        show(result.token);
        return;
      }
      refresh();
      open(null);
    } catch (reason) {
      fail(reason.message);
    } finally {
      wait(false);
    }
  }
  if (kind === "来源")
    return (
      <div className="stack">
        {dialog.docs.length
          ? dialog.docs.map((doc, index) => (
              <Source
                info={info}
                go={go}
                page={page}
                key={index}
                doc={doc}
                space={space}
              />
            ))
          : "暂无引用"}
      </div>
    );
  if (secret) return <code>{secret}</code>;
  return (
    <form className="stack" onSubmit={save}>
      {fields.map((name) => {
        if (name === "source_refs")
          return (
            <label key={name} className="field">
              原稿
              <select
                multiple
                required
                className="input"
                name={name}
                defaultValue={[
                  ...new Set(
                    item?.source_refs?.map((ref) => ref.split("#")[0]) || [],
                  ),
                ]}
              >
                {info.sources.map((entry) => {
                  let ref =
                    item?.source_refs
                      ?.find((value) => value.startsWith(entry.id + "@"))
                      ?.split("#")[0] || entry.id;
                  return (
                    <option key={entry.id} value={ref}>
                      {entry.name}
                    </option>
                  );
                })}
              </select>
            </label>
          );
        const Control = [
          "content",
          "markdown_body",
          "description",
          "fields",
        ].includes(name)
          ? "textarea"
          : "input";
        return (
          <label className="field" key={name}>
            {labels[name]}
            <Control
              className="input"
              name={name}
              rows={name === "markdown_body" ? 9 : 4}
              required={[
                "title",
                "name",
                "slug",
                "content",
                "page_key",
                "email",
                "token",
                "label",
              ].includes(name)}
              defaultValue={
                name === "fields"
                  ? JSON.stringify(
                      Object.fromEntries(
                        Object.entries(item?.config || {}).filter(
                          ([key]) =>
                            ![
                              "asset",
                              "content",
                              "url",
                              "version",
                              "schema_id",
                            ].includes(key),
                        ),
                      ),
                    )
                  : name === "source_refs"
                    ? item?.source_refs?.join(",")
                    : source && name !== "name"
                      ? item?.config?.[name]
                      : (item?.[name] ??
                        (name === "refresh_schedule" ? "manual" : ""))
              }
            />
          </label>
        );
      })}
      {source && (
        <>
          <select
            name="schema_id"
            defaultValue={item?.config?.schema_id}
            className="input"
          >
            <option value="">不使用蓝图</option>
            {info.schemas.map((schema) => (
              <option key={schema.id} value={schema.id}>
                {schema.title}
              </option>
            ))}
          </select>
          <label>
            导入正文
            <input
              type="file"
              accept=".txt,.md,.csv"
              onChange={async (event) => {
                const input = event.target;
                if (input.files[0])
                  input.form.elements.content.value =
                    await input.files[0].text();
              }}
            />
          </label>
          <label>
            配图
            <input name="asset" type="file" accept="image/*" />
          </label>
        </>
      )}
      {kind === "邀请成员" && (
        <select className="input" name="role">
          <option value="viewer">读者</option>
          <option value="editor">编辑者</option>
          {info.role === "owner" && <option value="admin">管理员</option>}
        </select>
      )}
      {error}
      <button disabled={busy} className="btn btn-primary">
        {busy ? "保存中…" : "确定"}
      </button>
    </form>
  );
}
