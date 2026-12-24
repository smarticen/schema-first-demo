import React, { useState } from "react";
import { api } from "./api";
const templates = [
  ["空白空间（不使用模板）", []],
  ["自然观察", ["天空观察", "植物物候", "鸟类观察", "溪流与湿地", "野外笔记"]],
  ["读书笔记", ["阅读计划", "章节摘记", "主题讨论", "阅读心得"]],
];
export default function NewSpace({ switchSpace, refresh, open }) {
  const [error, fail] = useState(""),
    [busy, wait] = useState(false);
  async function create(event) {
    event.preventDefault();
    const fields = new FormData(event.currentTarget);
    const name = fields.get("name").trim();
    if (!name) return;
    wait(true);
    let created;
    try {
      created = await api("spaces", {
        name,
        slug: "space-" + crypto.randomUUID(),
        refresh_schedule: "manual",
      });
      for (const [index, title] of templates[
        Number(fields.get("template"))
      ][1].entries())
        await api("meta-schemas", {
          title,
          space_id: created.id,
          schema_key: "type_" + index,
          properties: [{ key: "owner", label: "负责人", value_type: "string" }],
          blocks: [
            { key: "summary", title: "概览", rule: "summary" },
            { key: "detail", title: "操作步骤", rule: "procedure" },
          ],
        });
      refresh();
      switchSpace(created.id);
    } catch (reason) {
      if (created) refresh();
      fail(reason.message);
    } finally {
      wait(false);
    }
  }
  return (
    <form className="stack" onSubmit={create}>
      <label className="field">
        给空间起个名字
        <input
          name="name"
          required
          autoFocus
          className="input"
          placeholder="例如：数据中台、客服知识库"
        />
      </label>
      <div className="field">
        <label>选择起始方式</label>
        {templates.map(([title, schemas], index) => (
          <label className="radio-card" key={title}>
            <input
              type="radio"
              name="template"
              value={index}
              defaultChecked={!index}
            />
            <span>
              <strong>{title}</strong>
              <small className="muted" style={{ display: "block" }}>
                {schemas.join("、") || "从零开始，自由创建页面类型和内容板块。"}
              </small>
            </span>
          </label>
        ))}
      </div>
      {error}
      <div className="row push">
        <button
          type="button"
          className="btn btn-outline"
          onClick={() => open(null)}
        >
          取消
        </button>
        <button disabled={busy} className="btn btn-primary">
          创建空间
        </button>
      </div>
    </form>
  );
}
