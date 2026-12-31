import { ui } from "@client/pages/actions";
import { AddRow, RemoveRow, InputField } from "../components/controls";
import {
  bind,
  check,
  editRows,
  select,
  suggestions,
  topicNames,
  checklist,
  fields,
  type Row,
} from "./draftFields";
import { propertyControl } from "@client/wiki/rules";
import { useState } from "react";
import { create, fromJson, type JsonObject } from "@bufbuild/protobuf";
import { useQuery, useMutation } from "@connectrpc/connect-query";
import { X } from "lucide-react";
import {
  ClassifyDocumentRequestSchema,
  ClassificationSchema,
  ContextRowSchema,
  type Classification,
  type ContextRow,
  type Source,
} from "@client/source/v1/source_pb";
import type { MetaSchema } from "@client/metaschema/v1/metaschema_pb";
import type { FileLocation } from "@client/retrieval/v1/retrieval_pb";
import { getRawFile } from "@client/retrieval/v1/retrieval-RetrievalService_connectquery";
import { classifyDocument } from "@client/source/v1/source-SourceService_connectquery";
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
import type { PageListing } from "@client/wiki/v1/wiki_pb";

type Props = Pick<WorkspaceProps, "info" | "refresh" | "open" | "notify"> & {
  item: Source;
};
export function parseTargets(item: Source, types: MetaSchema[]) {
  const config = item.config;
  try {
    if (config["@targets"])
      return fromJson(ClassifyDocumentRequestSchema, {
        targets: JSON.parse(config["@targets"]),
      }).targets;
    const schema = types.find((t) => t.id === config.schema_id);
    if (!schema) return [];
    const target = create(ClassificationSchema, {
      schemaId: schema.id,
      topic: config.topic,
      eventId: config.event_id,
    });
    if (config["@values"]) target.values = parseAttributes(config["@values"]);
    for (const p of schema.properties)
      if (config[p.key] && !target.values[p.key])
        target.values[p.key] = packValues([{ value: config[p.key]! }]);
    const scopes = config["@scopes"] || config.scopes;
    const groups: JsonObject = scopes ? JSON.parse(scopes) : {};
    for (const [anchor, conditions] of Object.entries(groups)) {
      const parsed = fromJson(ClassificationSchema, { conditions });
      target.conditions.push(
        ...parsed.conditions.map((v) => ({ ...v, anchor })),
      );
    }
    return [target];
  } catch {
    return undefined;
  }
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
function caption(l: FileLocation, limit?: number) {
  return locate(l.locator || l.anchor) + " · " + excerpt(l).slice(0, limit);
}

const policies = new Map([
  ["value", "填写或沿用"],
  ["unknown", "原文未明确"],
  ["all", "定义范围内不限"],
]);
function conditionContext(
  schema: MetaSchema | undefined,
  item: Classification,
  pages: PageListing[],
  selected: FileLocation[],
) {
  const dimensions = schema?.properties.filter((f) => f.applicability) || [];
  const relation = dimensions.find(
    (f) => propertyControl(f.valueType) === "relation",
  );
  const subjects = relation
    ? attributeValues(item.values[relation.key]).filter(Boolean)
    : [];
  const candidates = pages.filter(
    (p) => p.schemaId === relation?.targetType && !p.archived,
  );
  const anchors = new Map([["*", "全部选中段落"]]);
  for (const l of selected) anchors.set(l.anchor, caption(l, 32));
  return {
    dimensions,
    relation,
    subjects,
    candidates,
    anchors,
    pages,
    space: schema?.spaceId || "",
  };
}

type ConditionProps = Row<ContextRow> & {
  context: ReturnType<typeof conditionContext>;
};
function Condition(props: ConditionProps) {
  const { item: row, patch, remove, context } = props;
  const { dimensions, relation, subjects, candidates, anchors, pages, space } =
    context;
  const field = fields(props);
  const isId = (value: string) => /^[0-9a-f-]{36}$/i.test(value);
  const stable = useOwner({
    space,
    id: isId(row.subject) ? row.subject : "",
    pages,
  });
  const byRef = (ref: string) =>
    candidates.find((p) => p.topicId === ref || p.pageKey === ref);
  const target =
    stable && stable.schemaId === relation?.targetType
      ? stable
      : byRef(row.subject);
  const objects = new Map(
    subjects.map((v) => {
      const known = byRef(v) || (v === row.subject ? target : undefined);
      return [v, known || isId(v) ? ownerCaption(known, candidates) : v];
    }),
  );
  function policy(key: string, mode: string) {
    const include = (list: string[], match: string) => {
      const rest = list.filter((v) => v !== key);
      return mode === match ? [...rest, key] : rest;
    };
    patch({
      values: replace(row.values, key, ""),
      unrestricted: include(row.unrestricted, "all"),
      unknown: include(row.unknown, "unknown"),
    });
  }
  return (
    <section className="condition-row">
      <div className="bar">
        {select(
          "适用位置",
          row.anchor || "*",
          (anchor) => patch({ anchor }),
          anchors,
          {
            missing: locate(row.anchor) + " · 不在选中段落中，请重选",
            disableMissing: true,
          },
        )}
        <RemoveRow icon={X} size={15} label="移除条件" onClick={remove} />
      </div>
      {dimensions.map((f) => {
        const { key, label } = f;
        if (propertyControl(f.valueType) === "relation")
          return select(label, ...field("subject"), objects, {
            key,
            empty: "请选择对应对象",
            missing: ownerCaption(target, candidates) + " · 请重选",
          });
        const mode = row.unknown.includes(key)
          ? "unknown"
          : row.unrestricted.includes(key)
            ? "all"
            : "value";
        const value = row.values[key] || "";
        const { options } = literalInput(f, value, target?.attributes || {});
        const constrained = !!f.refRelationProp || f.valuePolicy === "strict";
        const choose = (next: string) =>
          patch({ values: replace(row.values, key, next) });
        const disabled = mode !== "value";
        const placeholder = "留空沿用上层范围";
        return (
          <div className="row" key={key}>
            <label className="control grow">
              {label}
              {constrained && options.length ? (
                select(
                  label,
                  value,
                  choose,
                  new Map(options.map((v) => [v, v])),
                  {
                    inline: true,
                    disabled,
                    empty: placeholder,
                    missing: value + " · 请重选",
                  },
                )
              ) : (
                <input
                  type={
                    propertyControl(f.valueType) === "date" ? "date" : "text"
                  }
                  className="input"
                  {...{ disabled, placeholder }}
                  {...bind(value, choose)}
                />
              )}
            </label>
            {select("适用方式", mode, (v) => policy(key, v), policies, {
              name: label + "适用方式",
            })}
          </div>
        );
      })}
    </section>
  );
}
type TargetProps = {
  item: Classification;
  info: WorkspaceProps["info"];
  source: { title: string; locations: FileLocation[] };
  patch: (p: Partial<Classification>, whole?: boolean) => void;
  selection: ReturnType<typeof targetSelection>;
  multiple: boolean;
};
function Target(props: TargetProps) {
  const { item, patch, selection, info, source, multiple } = props;
  const { schemas: types, pages } = info;
  const { title: sourceTitle, locations } = source;
  const schema = types.find((t) => t.id === item.schemaId);
  const { whole, selected, checked, missing, assertions, conditions } =
    selection;
  function pick(anchors: string[]) {
    patch({ anchors }, false);
  }
  const evidence = checklist(checked, pick);
  const all = !!locations.length && selected.length === locations.length;
  const context = conditionContext(schema, item, pages, selected);
  const applicable = !!context.dimensions.length;
  const field = fields(props);
  const rows = editRows(...field("conditions"));
  const add = () => rows.insert(create(ContextRowSchema, { anchor: "*" }));
  const mark = (key: string, value: string) =>
    patch({ assertionKeys: replace(item.assertionKeys, key, value) });
  const count = Object.keys(item.assertionKeys).length;
  const list = "subjects-" + item.key;
  function choose(schemaId: string) {
    patch(
      create(ClassificationSchema, {
        key: item.key,
        schemaId,
        anchors: item.anchors,
      }),
    );
  }
  return (
    <div className="stack">
      {select("页面类型", item.schemaId, choose, types, { empty: "请选择" })}
      {schema && (
        <>
          <InputField
            label="页面主题"
            list={list}
            className="input target-title"
            {...bind(...field("topic"))}
            placeholder={sourceTitle || "留空使用原稿标题"}
            title="留空使用原稿标题"
          >
            {suggestions(list, topicNames(schema))}
          </InputField>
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
              {!multiple &&
                check(
                  "整份原稿（含后续新增段落）",
                  whole,
                  (whole) => patch({ anchors: [] }, whole),
                  !!missing.length,
                )}
              {!!locations.length &&
                ui.plain(
                  all ? "清空选择" : "全选当前段落",
                  () => pick(all ? [] : locations.map((l) => l.anchor)),
                  { disabled: !!missing.length },
                )}
            </div>
            <div className="anchor-list">
              {missing.map((key) =>
                evidence(key, locate(key) + " 已不存在，请重新选择"),
              )}
              {locations.map((l) => evidence(l.anchor, caption(l)))}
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
            <InputField
              label="事件标识"
              {...bind(...field("eventId"))}
              placeholder="同一事件保持不变"
            />
          )}
          <AttributeFields
            {...{ item, types, pages, schema }}
            set={(key, raw) =>
              patch({ values: replace(item.values, key, raw), comparisons: {} })
            }
          />
          <details open={!!assertions.length || undefined}>
            <summary>跨页面核对同一事实{count ? " · " + count : ""}</summary>
            <p className="muted">
              为同一事实填写相同的名称。系统会核对空间内适用范围相交的原稿，标出不一致的说法。每段只标记一项。
            </p>
            <div className="anchor-list">
              {selected.map((l) => (
                <InputField
                  key={l.anchor}
                  label={caption(l, 54)}
                  placeholder="例如　A 平台附件上限"
                  maxLength={96}
                  {...bind(item.assertionKeys[l.anchor] || "", (v) =>
                    mark(l.anchor, v),
                  )}
                />
              ))}
              {assertions.map((key) =>
                ui.plain(
                  `移除${locate(key)}的标记 · ${item.assertionKeys[key]}`,
                  () => mark(key, ""),
                  { key },
                ),
              )}
            </div>
          </details>
          {(applicable || !!item.conditions.length) && (
            <>
              <small className="muted">
                请按对象分行填写，段落条件只能收窄原文范围。不限仍须遵守清单和日期规则。原文没有说明时，选「原文未明确」。
              </small>
              {item.conditions.map((_, i) => (
                <Condition key={i} context={context} {...rows.at(i)} />
              ))}
              <AddRow disabled={!selected.length || !applicable} onClick={add}>
                添加适用条件
              </AddRow>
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
  const { locations } = data;
  const multiple = targets.length > 1;
  const selections = targets.map((t) => targetSelection(t, whole, locations));
  function row(i: number, wholeDraft = whole) {
    return editRows(targets, (targets) =>
      change({ whole: wholeDraft, targets }),
    ).at(i);
  }
  const ready = targets.every((t, i) => t.schemaId && selections[i]!.ready);
  const submit = () =>
    save.mutate({
      spaceId: info.id,
      sourceId: item.id,
      baseVersion: item.syncCursor,
      targets,
    });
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
            <RemoveRow
              icon={X}
              size={15}
              label="取消此归类"
              onClick={row(i, false).remove}
            />
          </div>
          <Target
            item={t}
            source={data}
            {...{ info, multiple }}
            selection={selections[i]!}
            patch={(p, wholeDraft) => row(i, wholeDraft).patch(p)}
          />
        </section>
      ))}
      {info.schemas.length ? (
        <AddRow
          className="plain-action"
          onClick={() => change(addTarget(draft, locations))}
        >
          指定目标页面
        </AddRow>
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
      {ui.primary("保存归类", submit, { disabled: save.isPending || !ready })}
    </div>
  );
}
