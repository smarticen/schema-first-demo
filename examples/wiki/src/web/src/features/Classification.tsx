import { useState } from "react";
import { create, fromJsonString } from "@bufbuild/protobuf";
import { useQuery, useMutation } from "@connectrpc/connect-query";
import { Plus, X } from "lucide-react";
import {
  ClassifyDocumentRequestSchema,
  ClassificationSchema,
  ContextRowSchema,
  type Classification,
  type ContextRow,
  type Source,
} from "@gen/source/v1/source_pb";
import type { MetaSchema } from "@gen/metaschema/v1/metaschema_pb";
import type { FileLocation } from "@gen/retrieval/v1/retrieval_pb";
import { getRawFile } from "@gen/retrieval/v1/retrieval-RetrievalService_connectquery";
import { classifyDocument } from "@gen/source/v1/source-SourceService_connectquery";
import { message, type WorkspaceProps } from "../app/workspace";
import { locate } from "./Raw";
import { isSourceBlock } from "../data/facts";
import { formatSummary } from "../data/summary";
import {
  attributeValues,
  packValues,
  parseAttributes,
} from "../data/attributeValues";
import { AttributeFields } from "./AttributeFields";
import { useOwner } from "./OrderedSets";
import {
  addTarget,
  classificationDraft,
  targetSelection,
} from "../data/classificationSelection";
import { ownerCaption } from "../data/orderDraft";
import { literalInput } from "../data/questionCriteria";
import type { PageListing } from "@gen/wiki/v1/wiki_pb";

type Props = Pick<WorkspaceProps, "info" | "refresh" | "open" | "notify"> & {
  item: Source;
};
export function parseTargets(item: Source, types: MetaSchema[]) {
  const config = item.config;
  if (config["@targets"]) {
    try {
      return fromJsonString(
        ClassifyDocumentRequestSchema,
        '{"targets":' + config["@targets"] + "}",
      ).targets;
    } catch {
      return undefined;
    }
  }
  const schema = types.find((t) => t.id === config.schema_id);
  if (!schema) return [];
  const target = create(ClassificationSchema, {
    schemaId: schema.id,
    topic: config.topic,
    eventId: config.event_id,
  });
  try {
    if (config["@values"]) target.values = parseAttributes(config["@values"]);
    for (const p of schema.properties)
      if (config[p.key] && !target.values[p.key])
        target.values[p.key] = packValues([{ value: config[p.key]! }]);
    const scopes = config["@scopes"] || config.scopes;
    if (scopes) {
      for (const [anchor, items] of Object.entries(
        JSON.parse(scopes) as Record<string, unknown>,
      )) {
        const parsed = fromJsonString(
          ClassificationSchema,
          JSON.stringify({ conditions: items }),
        );
        target.conditions.push(
          ...parsed.conditions.map((v) => ({ ...v, anchor })),
        );
      }
    }
  } catch {
    return undefined;
  }
  return [target];
}
function replace(fields: Record<string, string>, key: string, value: string) {
  const next = { ...fields };
  if (value) next[key] = value;
  else delete next[key];
  return next;
}
function excerpt(location: FileLocation) {
  const text = location.preview.trim();
  if (isSourceBlock(text)) return "原文声明";
  if (/^(?:\{\s*(?:"|\}|$)|\[\s*(?:\{|"|\]|$))/.test(text)) return "结构化数据";
  return (
    formatSummary(text) || (location.mediaIds.length ? "附件" : "无文字预览")
  );
}
function Condition({
  schema,
  row,
  locations,
  patch,
  remove,
  subjects,
  pages,
}: {
  schema: MetaSchema;
  row: ContextRow;
  locations: FileLocation[];
  patch: (p: Partial<ContextRow>) => void;
  remove: () => void;
  subjects: string[];
  pages: PageListing[];
}) {
  const dimensions = schema.properties.filter((f) => f.applicability);
  const relation = dimensions.find((f) => f.valueType === "relation");
  const isId = (value: string) => /^[0-9a-f-]{36}$/i.test(value);
  const stable = useOwner({
    space: schema.spaceId,
    id: isId(row.subject) ? row.subject : "",
    pages,
  });
  const candidates = pages.filter(
    (page) => page.schemaId === relation?.targetType && !page.archived,
  );
  const byRef = (ref: string) =>
    candidates.find((page) => page.topicId === ref || page.pageKey === ref);
  const target =
    stable && stable.schemaId === relation?.targetType
      ? stable
      : byRef(row.subject);
  return (
    <section className="condition-row">
      <div className="bar">
        <label className="control">
          适用位置
          <select
            className="input"
            value={row.anchor || "*"}
            onChange={(e) => patch({ anchor: e.target.value })}
          >
            <option value="*">全部选中段落</option>
            {row.anchor &&
              row.anchor !== "*" &&
              !locations.some((v) => v.anchor === row.anchor) && (
                <option value={row.anchor} disabled>
                  {locate(row.anchor)} · 不在选中段落中，请重选
                </option>
              )}
            {locations.map((v) => (
              <option key={v.anchor} value={v.anchor}>
                {locate(v.locator || v.anchor)} · {excerpt(v).slice(0, 32)}
              </option>
            ))}
          </select>
        </label>
        <button className="icon-btn" aria-label="移除条件" onClick={remove}>
          <X size={15} />
        </button>
      </div>
      {dimensions.map((f) => {
        if (f.valueType === "relation")
          return (
            <label key={f.key} className="control">
              {f.label}
              <select
                className="input"
                value={row.subject}
                onChange={(e) => patch({ subject: e.target.value })}
              >
                <option value="">请选择对应对象</option>
                {subjects.map((v) => {
                  const known =
                    byRef(v) || (v === row.subject ? target : undefined);
                  return (
                    <option key={v} value={v}>
                      {known || isId(v) ? ownerCaption(known, candidates) : v}
                    </option>
                  );
                })}
                {row.subject && !subjects.includes(row.subject) && (
                  <option value={row.subject}>
                    {ownerCaption(target, candidates)} · 请重选
                  </option>
                )}
              </select>
            </label>
          );
        const policy = row.unknown.includes(f.key)
          ? "unknown"
          : row.unrestricted.includes(f.key)
            ? "all"
            : "value";
        const value = row.values[f.key] || "";
        const { options } = literalInput(f, value, target?.attributes || {});
        const choose = (next: string) =>
          patch({ values: replace(row.values, f.key, next) });
        const constrained = !!f.refRelationProp || f.valuePolicy === "strict";
        return (
          <div key={f.key} className="row">
            <label className="control grow">
              {f.label}
              {constrained && options.length ? (
                <select
                  aria-label={f.label}
                  className="input"
                  disabled={policy !== "value"}
                  value={value}
                  onChange={(e) => choose(e.target.value)}
                >
                  <option value="">留空沿用上层范围</option>
                  {options.map((option) => (
                    <option key={option} value={option}>
                      {option}
                    </option>
                  ))}
                  {value && !options.includes(value) && (
                    <option value={value}>{value} · 请重选</option>
                  )}
                </select>
              ) : (
                <input
                  type={f.valueType === "date" ? "date" : "text"}
                  className="input"
                  disabled={policy !== "value"}
                  placeholder="留空沿用上层范围"
                  value={value}
                  onChange={(e) => choose(e.target.value)}
                />
              )}
            </label>
            <label className="control">
              适用方式
              <select
                className="input"
                aria-label={f.label + "适用方式"}
                value={policy}
                onChange={(e) => {
                  const v = e.target.value;
                  const without = (a: string[]) => a.filter((k) => k !== f.key);
                  patch({
                    values: replace(row.values, f.key, ""),
                    unrestricted:
                      v === "all"
                        ? [...without(row.unrestricted), f.key]
                        : without(row.unrestricted),
                    unknown:
                      v === "unknown"
                        ? [...without(row.unknown), f.key]
                        : without(row.unknown),
                  });
                }}
              >
                <option value="value">填写或沿用</option>
                <option value="unknown">原文未明确</option>
                <option value="all">定义范围内不限</option>
              </select>
            </label>
          </div>
        );
      })}
    </section>
  );
}
type TargetProps = {
  item: Classification;
  sourceTitle: string;
  types: MetaSchema[];
  locations: FileLocation[];
  pages: PageListing[];
  patch: (p: Partial<Classification>, whole?: boolean) => void;
  selection: ReturnType<typeof targetSelection>;
  multiple: boolean;
};
function Target({
  item,
  sourceTitle,
  types,
  locations,
  patch,
  selection,
  multiple,
  pages,
}: TargetProps) {
  const schema = types.find((t) => t.id === item.schemaId);
  const applicable = schema?.properties.some((p) => p.applicability);
  const owner = schema?.properties.find(
    (f) => f.applicability && f.valueType === "relation",
  );
  const subjects = owner
    ? attributeValues(item.values[owner.key]).filter(Boolean)
    : [];
  const { whole, selected, checked, missing, assertions, conditions } =
    selection;
  function pick(anchors: string[]) {
    patch({ anchors }, false);
  }
  const all = !!locations.length && selected.length === locations.length;
  return (
    <div className="stack">
      <label className="control">
        页面类型
        <select
          className="input"
          value={item.schemaId}
          onChange={(e) =>
            patch({
              ...create(ClassificationSchema),
              key: item.key,
              schemaId: e.target.value,
              anchors: item.anchors,
            })
          }
        >
          <option value="">请选择</option>
          {types.map((t) => (
            <option key={t.id} value={t.id}>
              {t.title}
            </option>
          ))}
        </select>
      </label>
      {schema && (
        <>
          <label className="control">
            页面主题
            <input
              list={"subjects-" + item.key}
              className="input target-title"
              value={item.topic}
              placeholder={sourceTitle || "留空使用原稿标题"}
              title="留空使用原稿标题"
              onChange={(e) => patch({ topic: e.target.value })}
            />
            <datalist id={"subjects-" + item.key}>
              {schema.instanceList
                .split("\n")
                .filter(Boolean)
                .map((v) => (
                  <option key={v} value={v.split("|")[0]} />
                ))}
            </datalist>
          </label>
          <details className="target-evidence" open={multiple || undefined}>
            <summary>
              {whole
                ? "使用全部原稿段落"
                : selected.length
                  ? "已选 " + selected.length + " 段"
                  : "请指定证据段落"}
              {missing.length > 0 && (
                <span className="muted">
                  {" "}
                  · {missing.length} 段已失效，请重选
                </span>
              )}
              {selected.length > 0 && (
                <span className="target-excerpts">
                  {selected.slice(0, 2).map((location) => (
                    <span key={location.anchor}>
                      <small>
                        {locate(location.locator || location.anchor)}
                      </small>
                      {excerpt(location)}
                    </span>
                  ))}
                  {selected.length > 2 && (
                    <small>另有 {selected.length - 2} 段，展开查看</small>
                  )}
                </span>
              )}
            </summary>
            <div className="row">
              {!multiple && (
                <label className="check">
                  <input
                    type="checkbox"
                    checked={whole}
                    disabled={!!missing.length}
                    onChange={(e) => patch({ anchors: [] }, e.target.checked)}
                  />
                  整份原稿（含后续新增段落）
                </label>
              )}
              {!!locations.length && (
                <button
                  type="button"
                  className="plain-action"
                  disabled={!!missing.length}
                  onClick={() =>
                    pick(all ? [] : locations.map((l) => l.anchor))
                  }
                >
                  {all ? "清空选择" : "全选当前段落"}
                </button>
              )}
            </div>
            <div className="anchor-list">
              {missing.map((key) => (
                <label key={key} className="check">
                  <input
                    type="checkbox"
                    checked
                    onChange={() => pick(item.anchors.filter((k) => k !== key))}
                  />
                  {locate(key)} 已不存在，请重新选择
                </label>
              ))}
              {locations.map((l) => (
                <label key={l.anchor} className="check">
                  <input
                    type="checkbox"
                    checked={checked.has(l.anchor)}
                    onChange={(e) =>
                      pick(
                        e.target.checked
                          ? [...checked, l.anchor]
                          : [...checked].filter((k) => k !== l.anchor),
                      )
                    }
                  />
                  {locate(l.locator || l.anchor)} · {excerpt(l)}
                </label>
              ))}
            </div>
          </details>
          {!whole && !selected.length && (
            <small role="status">请至少选中一段原稿。</small>
          )}
          {!!(assertions.length || conditions.length) && (
            <p role="alert" className="notice">
              有事实标记或适用条件落在选择范围外。请重新勾选对应段落，或调整下方的标记和条件。
            </p>
          )}
          {schema.kind === "record" && (
            <label className="control">
              事件标识
              <input
                className="input"
                value={item.eventId}
                onChange={(e) => patch({ eventId: e.target.value })}
                placeholder="同一事件保持不变"
              />
            </label>
          )}
          <AttributeFields
            {...{ item, types, pages, schema }}
            set={(key, raw) =>
              patch({ values: replace(item.values, key, raw), comparisons: {} })
            }
          />
          <details open={!!assertions.length || undefined}>
            <summary>
              跨页面核对同一事实
              {Object.keys(item.assertionKeys).length
                ? " · " + Object.keys(item.assertionKeys).length
                : ""}
            </summary>
            <p className="muted">
              为同一事实填写相同的名称。系统会核对空间内适用范围相交的原稿，标出不一致的说法。每段只标记一项。
            </p>
            <div className="anchor-list">
              {selected.map((l) => (
                <label key={l.anchor} className="control">
                  {locate(l.locator || l.anchor)} · {excerpt(l).slice(0, 54)}
                  <input
                    className="input"
                    value={item.assertionKeys[l.anchor] || ""}
                    placeholder="例如　A 平台附件上限"
                    maxLength={96}
                    onChange={(e) =>
                      patch({
                        assertionKeys: replace(
                          item.assertionKeys,
                          l.anchor,
                          e.target.value,
                        ),
                      })
                    }
                  />
                </label>
              ))}
              {assertions.map((key) => (
                <button
                  key={key}
                  className="plain-action"
                  onClick={() =>
                    patch({
                      assertionKeys: replace(item.assertionKeys, key, ""),
                    })
                  }
                >
                  移除{locate(key)}的标记 · {item.assertionKeys[key]}
                </button>
              ))}
            </div>
          </details>
          {(applicable || !!item.conditions.length) && (
            <>
              <small className="muted">
                请按对象分行填写，段落条件只能收窄原文范围。不限仍须遵守清单和日期规则。原文没有说明时，选「原文未明确」。
              </small>
              {item.conditions.map((row, i) => (
                <Condition
                  {...{ schema, row, subjects, pages }}
                  key={i}
                  locations={selected}
                  patch={(p) =>
                    patch({
                      conditions: item.conditions.map((q) =>
                        q === row ? { ...q, ...p } : q,
                      ),
                    })
                  }
                  remove={() =>
                    patch({
                      conditions: item.conditions.filter((q) => q !== row),
                    })
                  }
                />
              ))}
              <button
                className="plain-action secondary"
                disabled={!selected.length || !applicable}
                onClick={() =>
                  patch({
                    conditions: [
                      ...item.conditions,
                      create(ContextRowSchema, { anchor: "*" }),
                    ],
                  })
                }
              >
                <Plus size={15} />
                添加适用条件
              </button>
            </>
          )}
        </>
      )}
    </div>
  );
}

export default function ClassificationEditor({
  info,
  item,
  refresh,
  open,
  notify,
}: Props) {
  const { data, error } = useQuery(
    getRawFile,
    { spaceId: info.id, fileId: item.id, version: item.syncCursor },
    { gcTime: 0, retry: false },
  );
  const [draft, change] = useState(() =>
    classificationDraft(parseTargets(item, info.schemas)),
  );
  const save = useMutation(classifyDocument, {
    onSuccess() {
      open(null);
      notify("已保存归类，下次全局刷新时应用");
      refresh();
    },
  });
  if (!draft)
    return <p role="alert">无法读取原有归类。为避免覆盖，请先核对原稿。</p>;
  if (error) return <p role="alert">{message(error)}</p>;
  if (!data) return <p>正在读取原稿…</p>;
  const { targets, whole } = draft;
  const multiple = targets.length > 1;
  const selections = targets.map((t) =>
    targetSelection(t, whole, data.locations),
  );
  return (
    <div className="stack">
      <strong>{item.name}</strong>
      {item.config["@basis"] && (
        <p className="notice">
          请对照当前内容核实段落和条件。保存后以本次选中的原文为准。
        </p>
      )}
      {targets.map((t, i) => (
        <section className="target" key={t.key}>
          <div className="bar">
            <h3>目标页面 {i + 1}</h3>
            <button
              className="icon-btn"
              aria-label="取消此归类"
              onClick={() =>
                change({
                  whole: false,
                  targets: targets.filter((q) => q !== t),
                })
              }
            >
              <X size={15} />
            </button>
          </div>
          <Target
            item={t}
            sourceTitle={data.title}
            types={info.schemas}
            pages={info.pages}
            locations={data.locations}
            multiple={multiple}
            selection={selections[i]!}
            patch={(patch, wholeDraft = whole) =>
              change({
                whole: wholeDraft,
                targets: targets.map((v) => (v === t ? { ...t, ...patch } : v)),
              })
            }
          />
        </section>
      ))}
      {info.schemas.length ? (
        <button
          className="plain-action"
          onClick={() => change(addTarget(draft, data.locations))}
        >
          <Plus size={15} />
          指定目标页面
        </button>
      ) : (
        <p>请先在页面蓝图中添加类型。</p>
      )}
      {!targets.length && (
        <p className="muted">保存后，这份原稿会归入“未分类”。</p>
      )}
      {targets.length > 0 && (
        <small className="muted">
          保存后，下次全局刷新时应用归类。原稿内容保持不变。
        </small>
      )}
      {save.error && <p role="alert">{message(save.error)}</p>}
      <button
        className="btn btn-primary"
        disabled={
          save.isPending ||
          targets.some((t, i) => !t.schemaId || !selections[i]!.ready)
        }
        onClick={() =>
          save.mutate({
            spaceId: info.id,
            sourceId: item.id,
            baseVersion: item.syncCursor,
            targets,
          })
        }
      >
        保存归类
      </button>
    </div>
  );
}
