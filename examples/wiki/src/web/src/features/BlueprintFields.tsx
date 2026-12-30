import {
  useLayoutEffect,
  useRef,
  useState,
  type ChangeEvent,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import { create } from "@bufbuild/protobuf";
import {
  ChevronDown,
  ChevronUp,
  Plus,
  Trash2,
  ArrowUpRight,
  CalendarDays,
  Image,
  ListOrdered,
  Text,
  MoveHorizontal,
  SlidersHorizontal,
} from "lucide-react";
import {
  type ContentBlockDef,
  ContentBlockDefSchema,
  type MetaSchema,
  type PropertyDef,
  PropertyDefSchema,
} from "@gen/metaschema/v1/metaschema_pb";

import type { PageListing } from "@gen/wiki/v1/wiki_pb";
import { OrderedSets, OwnerLabel } from "./OrderedSets";
import { useOrderPage } from "./OrderPage";
import type { Moves } from "../data/mergeDefinitions";
import {
  choiceTitles,
  questionHints,
  questionTitle,
} from "../data/questionTitle";
import { RangeFields } from "./RangeFields";
import { Catalog } from "./Catalog";
import { QuestionFields } from "./QuestionFields";
import type { WorkspaceProps } from "../app/workspace";
import { useBlueprintSample } from "./BlueprintSample";
import "../styles/blueprint.css";

export const kinds: Record<string, string> = {
  text: "文本与标签",
  date: "日期",
  relation: "关联页面",
  ordered_set: "有序成员",
  range: "区间",
};
export const rules: Record<string, string> = {
  summary: "段落",
  procedure: "操作步骤",
  items: "列表",
};
const policies: Record<string, string> = {
  free: "开放填写",
  suggested: "推荐清单",
  strict: "仅限清单",
};
type Binding<T> = { item: T; patch: (values: Partial<T>) => void };

export function Options({ items }: { items: Record<string, string> }) {
  return Object.entries(items).map(([id, name]) => (
    <option key={id} value={id}>
      {name}
    </option>
  ));
}
function Identity({ item, patch }: Binding<MetaSchema>) {
  const event = item.kind === "record";
  return (
    <div className="stack">
      <label className="control">
        归类提示
        <input
          className="input"
          value={item.hint}
          onChange={(e) => patch({ hint: e.target.value })}
          placeholder="什么样的资料应当放在这里？"
        />
      </label>
      <div className="row">
        <label className="control">
          组织方式
          <select
            className="input"
            value={item.kind || "entity"}
            onChange={(e) =>
              patch({
                kind: e.target.value,
                instancePolicy: "free",
                instanceList: "",
              })
            }
          >
            <option value="entity">同一主题合为一页</option>
            <option value="record">每次事件单独成页</option>
          </select>
        </label>
        {!event && (
          <label className="control">
            可创建的主题
            <select
              className="input"
              value={item.instancePolicy || "free"}
              onChange={(e) =>
                patch({
                  instancePolicy: e.target.value,
                  instanceList:
                    e.target.value === "free" ? "" : item.instanceList,
                })
              }
            >
              <Options items={policies} />
            </select>
          </label>
        )}
      </div>
      {!event && item.instancePolicy && item.instancePolicy !== "free" && (
        <Catalog
          aliases
          value={item.instanceList}
          onChange={(instanceList) => patch({ instanceList })}
        />
      )}
      <label className="check">
        <input
          type="checkbox"
          checked={item.backfill}
          onChange={(e) => patch({ backfill: e.target.checked })}
        />
        重新检查未分类的历史原稿
      </label>
    </div>
  );
}

function TextSettings({
  item,
  patch,
  model,
  types,
}: Binding<PropertyDef> & { model: MetaSchema; types: MetaSchema[] }) {
  const dynamic = !!item.refRelationProp;
  const references = model.properties
    .filter(
      (r) =>
        r.valueType === "relation" &&
        r.targetType &&
        (!item.applicability || r.applicability),
    )
    .flatMap((r) =>
      (types.find((t) => t.id === r.targetType)?.properties || [])
        .filter((p) => p.valueType === "text" && !p.refRelationProp)
        .map((p) => ({
          id: r.key + "." + p.key,
          name: r.label + " → " + p.label,
        })),
    );
  const titles = choiceTitles(
    references.map((r) => ({ key: r.id, label: r.name })),
  );
  return (
    <>
      <div className="row">
        <label className="control">
          取值来源
          <select
            className="input"
            value={item.refRelationProp || item.valuePolicy || "free"}
            onChange={(e) => {
              const value = e.target.value,
                ref = value.includes(".");
              patch({
                valuePolicy: ref ? "strict" : value,
                refRelationProp: ref ? value : "",
                options: ref || value === "free" ? "" : item.options,
                comparison: "",
              });
            }}
          >
            <Options items={policies} />
            {!!references.length && (
              <optgroup label="跟随关联对象">
                {references.map((r) => (
                  <option key={r.id} value={r.id}>
                    {titles.get(r.id)}
                  </option>
                ))}
              </optgroup>
            )}
            {dynamic &&
              !references.some((r) => r.id === item.refRelationProp) && (
                <option value={item.refRelationProp}>需重新选择关联</option>
              )}
          </select>
        </label>
        {!dynamic && <small className="muted">按原值精确匹配</small>}
      </div>
      {!dynamic && item.valuePolicy && item.valuePolicy !== "free" && (
        <Catalog
          value={item.options}
          onChange={(options) => patch({ options })}
        />
      )}
      {dynamic && (
        <small className="muted">按每个关联对象实际提供的清单分别校验。</small>
      )}
    </>
  );
}
function PropertySettings({
  item: p,
  patch,
  model,
  types,
  pages,
  moves,
}: Binding<PropertyDef> & {
  moves?: Moves;
  model: MetaSchema;
  types: MetaSchema[];
  pages: PageListing[];
}) {
  const relation = p.valueType === "relation";
  const ordered = p.valueType === "ordered_set" || p.valueType === "range";
  return (
    <div className="stack">
      {relation && (
        <label className="control">
          关联的主题类型
          <select
            className="input"
            value={p.targetType}
            onChange={(e) => patch({ targetType: e.target.value })}
          >
            <option value="">请选择</option>
            {types
              .filter((t) => t.kind !== "record")
              .map((t) => (
                <option value={t.id} key={t.id}>
                  {t.title}
                </option>
              ))}
          </select>
        </label>
      )}
      {ordered && (
        <RangeFields
          key={p.ownerRelation}
          item={p}
          {...{ patch, model, types, pages, moves }}
        />
      )}
      {p.valueType === "text" && (
        <TextSettings item={p} {...{ patch, model, types }} />
      )}
      <div className="row">
        <label className="check">
          <input
            type="checkbox"
            checked={p.required}
            onChange={(e) => patch({ required: e.target.checked })}
          />
          必填
        </label>
        {(ordered || relation || p.valueType === "text") && (
          <label className="check">
            <input
              type="checkbox"
              checked={p.multiple}
              onChange={(e) => patch({ multiple: e.target.checked })}
            />
            可多选
          </label>
        )}
        {!ordered && (
          <label className="check">
            <input
              type="checkbox"
              checked={p.applicability}
              onChange={(e) =>
                patch({
                  applicability: e.target.checked,
                })
              }
            />
            {relation ? "作为适用对象" : "用作适用条件"}
          </label>
        )}
      </div>
    </div>
  );
}
function SectionSettings({ item, patch }: Binding<ContentBlockDef>) {
  return (
    <div className="stack">
      <input
        className="input"
        aria-label="撰写要求"
        placeholder="可补充撰写要求"
        value={item.instructions}
        onChange={(e) => patch({ instructions: e.target.value })}
      />
      <label className="check">
        <input
          type="checkbox"
          checked={item.required}
          onChange={(e) => patch({ required: e.target.checked })}
        />
        必须有内容
      </label>
    </div>
  );
}
function Skeleton({ rule }: { rule: string }) {
  return (
    <span className={"block-preview " + rule} aria-hidden>
      <span className="skeleton-lines">
        <i />
        <i />
        <i />
      </span>
      {rule === "procedure" && (
        <span>
          <Image size={17} />
          图片 / 动图
        </span>
      )}
    </span>
  );
}

const propertyIcons: Record<string, typeof Text> = {
  date: CalendarDays,
  relation: ArrowUpRight,
  ordered_set: ListOrdered,
  range: MoveHorizontal,
};

// Position helps readers distinguish equal names, but only the field key
// identifies the same property before and after a reorder.
function propertyHints(schema: MetaSchema, types: MetaSchema[] = []) {
  const groups = new Map<string, PropertyDef[]>();
  for (const field of schema.properties) {
    const name = field.label.trim();
    if (!name) continue;
    const group = groups.get(name) ?? [];
    group.push(field);
    groups.set(name, group);
  }
  const hints = new Map<string, string>();
  for (const group of groups.values()) {
    if (group.length < 2) continue;
    group.forEach((field, index) => {
      const target =
        field.targetType && types.find((t) => t.id === field.targetType)?.title;
      const set =
        field.orderedSetId &&
        schema.orderedSets.find((s) => s.id === field.orderedSetId)?.label;
      const question = schema.questions.find(
        (q) => q.primaryField === field.key || q.axisIds.includes(field.key),
      );
      const context =
        target ||
        set ||
        question?.label ||
        (field.valueType === "text" &&
          !field.refRelationProp &&
          policies[field.valuePolicy]);
      hints.set(
        field.key,
        ["同名属性 " + (index + 1) + "/" + group.length, context]
          .filter(Boolean)
          .join(" · "),
      );
    });
  }
  return hints;
}

function PropertyHint({ hint, fieldKey }: { hint?: string; fieldKey: string }) {
  if (!hint) return null;
  return (
    <details className="property-hint">
      <summary title="查看固定编号">{hint}</summary>
      <span>
        固定编号 <code>{fieldKey}</code>
      </span>
    </details>
  );
}

// Both modes share row keys, order and the same draft. The reading view
// replaces the editable names with shortcuts back to those exact inputs.
type RowProps = {
  item: PropertyDef | ContentBlockDef;
  index: number;
  size: number;
  hint?: string;
  prefix: string;
  fullPage: boolean;
  jump: (target: string) => void;
  move: (delta?: number) => void;
  rename: (name: string) => void;
  changeType: (value: string) => void;
  sample?: ReactNode;
  children: ReactNode;
};

function PageRow({
  item,
  index,
  size,
  hint,
  prefix,
  fullPage,
  jump,
  move,
  rename,
  changeType,
  sample,
  children,
}: RowProps) {
  const [expanded, toggle] = useState(false);
  const property = "valueType" in item;
  const kind = property ? "属性" : "板块";
  const name = property ? item.label : item.title;
  const mode = property ? item.valueType : item.rule;
  const options = property ? kinds : rules;
  const Icon = propertyIcons[mode] ?? Text;
  const id = prefix + "-" + index;
  const settingsId = id + "-settings";
  const flags = [
    item.required && "必填",
    property && item.multiple && "多选",
    property && item.applicability && "适用范围",
  ]
    .filter(Boolean)
    .join(" · ");
  const label = name.trim() || "未命名" + kind;
  const summary = [options[mode], flags].filter(Boolean).join(" · ");
  const nameProps = {
    id,
    className: "row-name",
    "aria-label": kind + "名称",
    "aria-description": hint,
    value: name,
    placeholder: kind + "名称",
    onChange: (e: ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) =>
      rename(e.currentTarget.value.replace(/[\r\n]/g, "")),
    onKeyDown: (e: KeyboardEvent<HTMLInputElement | HTMLTextAreaElement>) => {
      if (e.nativeEvent.isComposing || e.keyCode === 229) return;
      if (property && e.key === "Enter") e.preventDefault();
      if (!e.shiftKey || !(e.ctrlKey || e.metaKey)) return;
      const delta = e.key === "ArrowUp" ? -1 : e.key === "ArrowDown" ? 1 : 0;
      if (delta && index + delta >= 0 && index + delta < size) {
        e.preventDefault();
        move(delta);
      }
    },
  };
  return (
    <div
      className={
        "ordered-field " + (property ? "page-property" : "page-section")
      }
    >
      <div className="blueprint-line">
        {property && <Icon size={16} aria-hidden />}
        {fullPage ? (
          <button
            type="button"
            className="row-preview"
            aria-label={"编辑" + kind + " " + (index + 1) + " " + label}
            aria-description={[summary, hint].filter(Boolean).join(" · ")}
            onClick={() => jump(id)}
          >
            <span className="row-name">{label}</span>
            <span>{summary}</span>
          </button>
        ) : (
          <>
            {property ? (
              <span className="property-input" data-name={name}>
                <textarea rows={1} aria-multiline={false} {...nameProps} />
              </span>
            ) : (
              <input {...nameProps} />
            )}
            <select
              className="row-kind"
              value={mode}
              aria-label={kind + "形式"}
              onChange={(e) => {
                const next = e.target.value;
                changeType(next);
                if (
                  property &&
                  ["relation", "ordered_set", "range"].includes(next)
                )
                  toggle(true);
              }}
            >
              <Options items={options} />
            </select>
            {flags && <small className="row-flags">{flags}</small>}
            <button
              type="button"
              className="icon-btn row-settings"
              aria-expanded={expanded}
              aria-controls={settingsId}
              title={kind + "设置"}
              aria-label={kind + "设置 " + (index + 1)}
              onClick={() => toggle(!expanded)}
            >
              <SlidersHorizontal size={15} />
            </button>
            <Tools {...{ index, size, move }} />
          </>
        )}
      </div>
      <PropertyHint hint={hint} fieldKey={item.key} />
      {!property && (sample ?? <Skeleton rule={mode} />)}
      <div
        id={settingsId}
        className="blueprint-rules"
        hidden={!expanded || fullPage}
      >
        {expanded && children}
      </div>
    </div>
  );
}

function reorder<T>(rows: T[], index: number, delta?: number) {
  const list = rows.slice();
  const moved = list.splice(index, 1);
  if (delta !== undefined) list.splice(index + delta, 0, ...moved);
  return list;
}
function Tools({
  index,
  size,
  move,
}: {
  index: number;
  size: number;
  move: (delta?: number) => void;
}) {
  return (
    <div className="field-tools">
      <button
        className="icon-btn"
        disabled={!index}
        onClick={() => move(-1)}
        aria-label="上移"
        title="上移"
      >
        <ChevronUp size={15} />
      </button>
      <button
        className="icon-btn"
        disabled={index === size - 1}
        onClick={() => move(1)}
        aria-label="下移"
        title="下移"
      >
        <ChevronDown size={15} />
      </button>
      <button
        className="icon-btn"
        onClick={() => move()}
        aria-label="移除"
        title="移除"
      >
        <Trash2 size={14} />
      </button>
    </div>
  );
}
const key = () => "f_" + crypto.randomUUID().replaceAll("-", "").slice(0, 12);
export function BlueprintFields({
  previewId,
  fullPage,
  edit,
  item,
  patch,
  types,
  published,
  workspace,
  moves,
}: Binding<MetaSchema> & {
  previewId: string;
  fullPage: boolean;
  edit: () => void;
  moves?: Moves;
  types: MetaSchema[];
  published: MetaSchema[];
  workspace: WorkspaceProps;
}) {
  const { pages } = workspace.info;
  const sample = useBlueprintSample(workspace, item, fullPage);
  const { properties, blocks } = item;
  const hints = propertyHints(item, types);
  const pendingFocus = useRef("");
  const propertyId = previewId + "-property";
  const blockId = previewId + "-block";
  function jump(target: string) {
    pendingFocus.current = target;
    edit();
  }
  useLayoutEffect(() => {
    if (fullPage) {
      document.getElementById(previewId)?.scrollIntoView({ block: "start" });
    } else if (pendingFocus.current) {
      const target = document.getElementById(pendingFocus.current);
      target?.focus({ preventScroll: true });
      target?.scrollIntoView({ block: "nearest", inline: "nearest" });
      pendingFocus.current = "";
    }
  }, [fullPage, previewId, item]);
  function focusAfterMove(
    prefix: string,
    index: number,
    count: number,
    delta?: number,
  ) {
    const next =
      delta === undefined ? Math.min(index, count - 2) : index + delta;
    pendingFocus.current = prefix + "-" + (next < 0 ? "add" : next);
  }
  const title = item.title.trim() || "未命名类型";
  return (
    <section
      className="blueprint-page"
      id={previewId}
      aria-label="页面效果"
      data-full={fullPage || undefined}
    >
      {fullPage ? (
        <button
          type="button"
          className="page-name"
          aria-label={"编辑类型名称 " + title}
          onClick={() => jump(previewId + "-title")}
        >
          {title}
        </button>
      ) : (
        <input
          id={previewId + "-title"}
          aria-label="页面类型名称"
          required
          className="page-name"
          placeholder="未命名类型"
          value={item.title}
          onChange={(e) => patch({ title: e.target.value })}
        />
      )}
      {!item.title.trim() && !fullPage && (
        <small className="muted">先填写页面类型名称，再预览影响。</small>
      )}
      {sample.picker}
      <div className="property-list" role="group" aria-label="页面属性">
        {properties.map((p, index) => {
          const update = (values: Partial<PropertyDef>) =>
            patch({
              properties: properties.map((q) =>
                p === q ? { ...p, ...values } : q,
              ),
            });
          return (
            <PageRow
              key={p.key}
              item={p}
              prefix={propertyId}
              hint={hints.get(p.key)}
              {...{ fullPage, jump, index }}
              size={properties.length}
              rename={(label) => update({ label })}
              changeType={(valueType) =>
                update({
                  valueType,
                  options: "",
                  valuePolicy: "free",
                  multiple: false,
                  comparison: "",
                  targetType: "",
                  refRelationProp: "",
                  applicability: false,
                  ownerRelation: "",
                  orderedSetId: "",
                  ranges: [],
                })
              }
              move={(delta) => {
                focusAfterMove(propertyId, index, properties.length, delta);
                patch({ properties: reorder(properties, index, delta) });
              }}
            >
              <PropertySettings
                item={p}
                model={item}
                {...{ moves, types, pages }}
                patch={update}
              />
            </PageRow>
          );
        })}
        {!fullPage && (
          <button
            className="plain-action secondary"
            type="button"
            id={propertyId + "-add"}
            onClick={() => {
              pendingFocus.current = propertyId + "-" + properties.length;
              patch({
                properties: [
                  ...properties,
                  create(PropertyDefSchema, {
                    key: key(),
                    valueType: "text",
                    valuePolicy: "free",
                  }),
                ],
              });
            }}
          >
            <Plus size={15} />
            添加属性
          </button>
        )}
      </div>
      <div className="section-list" role="group" aria-label="正文板块">
        {blocks.map((block, index) => {
          const update = (values: Partial<ContentBlockDef>) =>
            patch({
              blocks: blocks.map((q) =>
                block === q ? { ...block, ...values } : q,
              ),
            });
          return (
            <PageRow
              key={block.key}
              item={block}
              prefix={blockId}
              sample={sample.content(block)}
              {...{ fullPage, jump, index }}
              size={blocks.length}
              rename={(title) => update({ title })}
              changeType={(rule) => update({ rule })}
              move={(delta) => {
                focusAfterMove(blockId, index, blocks.length, delta);
                patch({ blocks: reorder(blocks, index, delta) });
              }}
            >
              <SectionSettings item={block} patch={update} />
            </PageRow>
          );
        })}
        {!fullPage && (
          <button
            className="plain-action secondary"
            type="button"
            id={blockId + "-add"}
            onClick={() => {
              pendingFocus.current = blockId + "-" + blocks.length;
              patch({
                blocks: [
                  ...blocks,
                  create(ContentBlockDefSchema, {
                    key: key(),
                    rule: "summary",
                  }),
                ],
              });
            }}
          >
            <Plus size={15} />
            添加板块
          </button>
        )}
      </div>
      <div className="blueprint-options" hidden={fullPage}>
        <details>
          <summary>页面归类与组织方式</summary>
          <Identity {...{ item, patch }} />
        </details>
        <OrderedSets {...{ item, types, pages, published, patch, moves }} />
        <QuestionFields {...{ item, published, types, patch }} />
      </div>
    </section>
  );
}

export function Published({
  schema,
  pages,
  source = "线上清单",
}: {
  schema: MetaSchema;
  pages: PageListing[];
  source?: string;
}) {
  const page = useOrderPage(schema.orderedSets, source);
  const fields = propertyHints(schema);
  const hints = questionHints(schema);
  return (
    <div className="blueprint-sample">
      <strong>{schema.title}</strong>
      {schema.hint && <p>{schema.hint}</p>}
      {schema.properties.map((p) => (
        <div className="line" key={p.key}>
          <div>
            {p.label || "未命名属性"}
            <PropertyHint hint={fields.get(p.key)} fieldKey={p.key} />
          </div>
          <small>
            {kinds[p.valueType]}
            {p.required && " · 必填"}
            {p.applicability && " · 适用范围"}
          </small>
        </div>
      ))}
      {page.controls}
      {page.entries.map(({ value: set }) => (
        <section key={JSON.stringify([set.id, set.ownerId])}>
          <h4>
            {set.label} ·{" "}
            <OwnerLabel id={set.ownerId} space={schema.spaceId} pages={pages} />
          </h4>
          {set.branches.map((b) => (
            <div key={b.id} className="line">
              <span>
                {b.label} · 第 {b.revision} 次修订
              </span>
              <small>{b.members.map((m) => m.label).join(" → ")}</small>
            </div>
          ))}
        </section>
      ))}
      {schema.questions.map((q) => (
        <div key={q.id} className="line">
          {questionTitle(q, hints.get(q.id))}
          <small>
            {[q.primaryField, ...q.axisIds]
              .map((key) => schema.properties.find((p) => p.key === key)?.label)
              .filter(Boolean)
              .join("、") || "无条件"}
          </small>
        </div>
      ))}
      {schema.blocks.map((s) => (
        <section key={s.key}>
          <h4>{s.title}</h4>
          <Skeleton rule={s.rule} />
        </section>
      ))}
    </div>
  );
}
