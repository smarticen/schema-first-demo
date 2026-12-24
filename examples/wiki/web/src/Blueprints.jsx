import React, { useState } from "react";
import { api } from "./api";
const types = {
  string: "文本 / 标签",
  number: "数字",
  boolean: "布尔",
  version: "版本 / 版本范围",
  relation: "关联实体类型",
  date: "日期",
  enum: "枚举",
};
const rules = {
  summary: "概述",
  procedure: "操作步骤",
  items: "条目列表",
  text: "文本",
  code: "代码",
  media: "图片或动图",
  table: "表格",
};
const createDraft = () => ({
  schema_key: "type_" + crypto.randomUUID().slice(0, 8),
  title: "",
  properties: [],
  blocks: [],
});
export default function Blueprints({ info, refresh, notify }) {
  const [id, select] = useState(info.schemas[0]?.id || ""),
    [draft, change] = useState(null),
    [report, show] = useState(null),
    [busy, wait] = useState(false);
  const current = info.schemas.find((item) => item.id === id);
  const model = draft || current || { title: "", properties: [], blocks: [] };
  const patch = (fields) => {
    show(null);
    change({ ...model, ...fields });
  };
  function choose(key) {
    if (draft && !confirm("放弃未保存的修改？")) return;
    show(null);
    select(key);
    change(key ? null : createDraft());
  }
  async function save(commit) {
    wait(true);
    try {
      const body = {
        kind: model.kind || "entity",
        instance_policy:
          model.kind === "record" ? "free" : model.instance_policy || "free",
        instance_list: model.kind === "record" ? "" : model.instance_list || "",
        title: model.title.trim(),
        space_id: info.id,
        schema_key: model.schema_key,
        properties: model.properties || [],
        blocks: model.blocks || [],
      };
      if (!body.title || !body.schema_key) throw Error("请填写类型名称和标识");
      for (const fields of [body.properties, body.blocks]) {
        if (
          new Set(fields.map((field) => field.key)).size !== fields.length ||
          fields.some(
            (field) =>
              !field.key ||
              !(field.label || field.title) ||
              (field.value_type === "relation" && !field.target_type),
          )
        )
          throw Error("请补齐名称、唯一标识和关联类型");
      }
      if (current && !commit) {
        show(
          await api("meta-schemas/" + id + "/diff", {
            proposed_properties: body.properties,
            proposed_blocks: body.blocks,
          }),
        );
        return;
      }
      const saved = await api(
        current
          ? "meta-schemas/" +
              id +
              "?update_mask=title,properties,blocks,kind,instance_policy,instance_list"
          : "meta-schemas",
        { ...body, id: current?.id, version: current?.version },
        current ? "PUT" : "POST",
      );
      select(saved.id);
      change(null);
      show(null);
      refresh();
      notify("蓝图已保存");
    } catch (error) {
      notify(error.message);
    } finally {
      wait(false);
    }
  }
  async function remove() {
    if (!confirm("删除此类型？")) return;
    try {
      await api("meta-schemas/" + id, undefined, "DELETE");
      select("");
      change(null);
      refresh();
    } catch (error) {
      notify(error.message);
    }
  }
  return (
    <div className="blueprint-grid">
      <div className="type-tree-box">
        {info.schemas.map((schema) => (
          <button
            key={schema.id}
            className={"type-tree-btn " + (schema.id === id ? "active" : "")}
            onClick={() => choose(schema.id)}
          >
            {schema.title}
            <small className="tag">
              {schema.kind === "record" ? "记录" : "实体"}
            </small>
          </button>
        ))}
        <button className="type-tree-add" onClick={() => choose("")}>
          ＋ 新建类型
        </button>
      </div>
      {current || draft ? (
        <section className="blueprint-paper stack">
          <input
            className="bp-title-input"
            placeholder="页面类型"
            value={model.title}
            onChange={(event) => patch({ title: event.target.value })}
          />
          <input
            className="input"
            aria-label="类型标识"
            disabled={!!current}
            value={model.schema_key}
            onChange={(event) => patch({ schema_key: event.target.value })}
          />
          <div className="row bp-options">
            <label>
              类型定位{" "}
              <select
                className="bp-inline-sel"
                value={model.kind || "entity"}
                onChange={(event) => patch({ kind: event.target.value })}
              >
                <option value="entity">实体（同主题持续演进）</option>
                <option value="record">记录（按事件独立固化）</option>
              </select>
            </label>
            {model.kind !== "record" && (
              <label>
                实体范围{" "}
                <select
                  className="bp-inline-sel"
                  value={model.instance_policy || "free"}
                  onChange={(event) =>
                    patch({ instance_policy: event.target.value })
                  }
                >
                  <option value="free">自动发现新建</option>
                  <option value="suggested">推荐清单</option>
                  <option value="strict">仅限固定清单</option>
                </select>
              </label>
            )}
          </div>
          {model.kind !== "record" &&
            ["suggested", "strict"].includes(model.instance_policy) && (
              <label>
                {model.instance_policy === "strict"
                  ? "固定实体清单"
                  : "推荐实体清单"}
                <input
                  className="input"
                  value={model.instance_list || ""}
                  placeholder="用逗号分隔"
                  onChange={(event) =>
                    patch({ instance_list: event.target.value })
                  }
                />
              </label>
            )}
          {["properties", "blocks"].map((key) => {
            const property = key === "properties",
              items = model[key] || [];
            return (
              <section className="stack" key={key}>
                <h3>{property ? "属性与关联" : "内容区块"}</h3>
                {items.map((item, index) => {
                  const update = (changes) =>
                    patch({
                      [key]: items.map((entry, position) =>
                        index === position ? { ...entry, ...changes } : entry,
                      ),
                    });
                  function move(delta) {
                    const next = items.slice();
                    next.splice(index, 1);
                    next.splice(index + delta, 0, item);
                    patch({ [key]: next });
                  }
                  const label = property ? "label" : "title",
                    kind = property ? "value_type" : "rule";
                  return (
                    <div className="bp-block-card stack" key={index}>
                      <div className="row">
                        <input
                          className="bp-block-name"
                          placeholder={property ? "属性名称" : "章节标题"}
                          value={item[label] || ""}
                          onChange={(event) =>
                            update({ [label]: event.target.value })
                          }
                        />
                        <select
                          className="bp-inline-sel"
                          value={item[kind] || "text"}
                          onChange={(event) =>
                            update({ [kind]: event.target.value })
                          }
                        >
                          {Object.entries(property ? types : rules).map(
                            ([value, name]) => (
                              <option key={value} value={value}>
                                {name}
                              </option>
                            ),
                          )}
                        </select>
                        <label>
                          <input
                            type="checkbox"
                            checked={!!item.required}
                            onChange={(event) =>
                              update({ required: event.target.checked })
                            }
                          />{" "}
                          必填
                        </label>
                        <button disabled={!index} onClick={() => move(-1)}>
                          ↑
                        </button>
                        <button
                          disabled={index === items.length - 1}
                          onClick={() => move(1)}
                        >
                          ↓
                        </button>
                        <button
                          onClick={() =>
                            patch({
                              [key]: items.filter((entry) => entry !== item),
                            })
                          }
                        >
                          移除
                        </button>
                      </div>
                      <input
                        className="input"
                        aria-label="字段标识"
                        value={item.key}
                        onChange={(event) =>
                          update({ key: event.target.value })
                        }
                      />
                      {["string", "enum"].includes(item.value_type) && (
                        <div className="row">
                          <select
                            aria-label="取值规范"
                            className="bp-inline-sel"
                            value={item.value_policy || "free"}
                            onChange={(event) =>
                              update({ value_policy: event.target.value })
                            }
                          >
                            <option value="free">自由填写</option>
                            <option value="suggested">推荐取值</option>
                            <option value="strict">固定取值</option>
                          </select>
                          {["suggested", "strict"].includes(
                            item.value_policy,
                          ) && (
                            <input
                              className="input"
                              placeholder="取值用逗号分隔"
                              value={item.options || ""}
                              onChange={(event) =>
                                update({ options: event.target.value })
                              }
                            />
                          )}
                        </div>
                      )}
                      {item.value_type === "relation" && (
                        <div className="row">
                          <select
                            className="input"
                            aria-label="关联目标实体"
                            value={item.target_type || ""}
                            onChange={(event) =>
                              update({ target_type: event.target.value })
                            }
                          >
                            <option value="">关联类型</option>
                            {info.schemas
                              .filter(
                                (entry) =>
                                  entry.kind !== "record" && entry.id !== id,
                              )
                              .map((entry) => (
                                <option value={entry.id} key={entry.id}>
                                  {entry.title}
                                </option>
                              ))}
                          </select>
                          <label>
                            <input
                              type="checkbox"
                              checked={!!item.multiple}
                              onChange={(event) =>
                                update({ multiple: event.target.checked })
                              }
                            />{" "}
                            允许多选
                          </label>
                        </div>
                      )}
                      {!property && (
                        <>
                          <textarea
                            className="input"
                            placeholder="编译要求"
                            value={item.instructions || ""}
                            onChange={(event) =>
                              update({ instructions: event.target.value })
                            }
                          />
                          <div className="bp-skeleton">
                            {item.rule === "procedure"
                              ? "① ━━━━━　② ━━━━"
                              : item.rule === "media"
                                ? "▧ 图片或动图"
                                : "━━━━━━━　━━━━"}
                          </div>
                        </>
                      )}
                    </div>
                  );
                })}
                <button
                  className="bp-add-block-btn"
                  onClick={() =>
                    patch({
                      [key]: [
                        ...items,
                        {
                          key: "field_" + crypto.randomUUID().slice(0, 6),
                          ...(property
                            ? { label: "", value_type: "string" }
                            : { title: "", rule: "summary" }),
                        },
                      ],
                    })
                  }
                >
                  ＋ {property ? "添加属性" : "添加区块"}
                </button>
                {property && (
                  <button
                    className="bp-add-block-btn"
                    onClick={() =>
                      patch({
                        properties: [
                          ...items,
                          {
                            key: "relation_" + crypto.randomUUID().slice(0, 6),
                            label: "",
                            value_type: "relation",
                          },
                        ],
                      })
                    }
                  >
                    ＋ 添加关联
                  </button>
                )}
              </section>
            );
          })}
          {report && (
            <div role="status">
              {report.warnings?.join("、") || "未发现破坏性变更"}
              {report.impacted_page_keys?.length > 0 && (
                <p>影响页面 {report.impacted_page_keys.join("、")}</p>
              )}
            </div>
          )}
          <div className="row">
            <button
              className="btn btn-primary"
              disabled={busy || !draft || !!report?.impacted_page_keys?.length}
              onClick={() => save(!!report)}
            >
              {current && !report ? "检查变更" : "保存蓝图"}
            </button>
            <button
              onClick={() => {
                change(null);
                show(null);
              }}
            >
              放弃修改
            </button>
            {current && (
              <button className="btn btn-danger" onClick={remove}>
                删除类型
              </button>
            )}
          </div>
        </section>
      ) : (
        <div className="empty-box">请选择或新建页面类型</div>
      )}
    </div>
  );
}
