import { groupByKey } from "../data/groupBy";
import {
  AddRow,
  InputField,
  Options,
  RowTools,
  SelectField,
} from "../components/controls";
import {
  bind,
  check,
  editRows,
  fields,
  select,
  type Binding,
  type Blueprint,
  type PropertyEditor,
} from "./draftFields";
import {
  propertyControl,
  orderedProperty,
  propertyLabels as kinds,
  catalog,
} from "@client/wiki/rules";
import {
  useLayoutEffect,
  useRef,
  useState,
  type ComponentProps,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import { create } from "@bufbuild/protobuf";
import {
  ArrowUpRight,
  CalendarDays,
  Image,
  ListOrdered,
  Text,
  MoveHorizontal,
  SlidersHorizontal,
} from "lucide-react";
import {
  ContentBlockDefSchema,
  PropertyDefSchema,
  type ContentBlockDef,
  type MetaSchema,
  type PropertyDef,
} from "@client/metaschema/v1/metaschema_pb";

import type { PageListing } from "@client/wiki/v1/wiki_pb";
import { OrderedSets, OwnerLabel } from "./OrderedSets";
import { useOrderPage } from "./OrderPage";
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

const { section: rules, policy: policies } = catalog;
const organizations = new Map([
  ["entity", "同一主题合为一页"],
  ["record", "每次事件单独成页"],
]);
const policiesById = new Map(Object.entries(policies));

function Identity({ item, patch }: Binding<MetaSchema>) {
  const entity = item.kind !== "record";
  return (
    <div className="stack">
      <InputField
        label="归类提示"
        {...bind(item.hint, (hint) => patch({ hint }))}
        placeholder="什么样的资料应当放在这里？"
      />
      <div className="row">
        {select(
          "组织方式",
          item.kind || "entity",
          (kind) => patch({ kind, instancePolicy: "free", instanceList: "" }),
          organizations,
        )}
        {entity &&
          select(
            "可创建的主题",
            item.instancePolicy || "free",
            (instancePolicy) =>
              patch({
                instancePolicy,
                instanceList:
                  instancePolicy === "free" ? "" : item.instanceList,
              }),
            policiesById,
          )}
      </div>
      {entity && item.instancePolicy && item.instancePolicy !== "free" && (
        <Catalog
          aliases
          value={item.instanceList}
          onChange={(instanceList) => patch({ instanceList })}
        />
      )}
      {check("重新检查未分类的历史原稿", item.backfill, (backfill) =>
        patch({ backfill }),
      )}
    </div>
  );
}

function TextSettings({ item, patch, blueprint }: PropertyEditor) {
  const { item: model, types } = blueprint;
  const dynamic = !!item.refRelationProp;
  const references = model.properties
    .filter(
      (r) =>
        propertyControl(r.valueType) === "relation" &&
        r.targetType &&
        (!item.applicability || r.applicability),
    )
    .flatMap((r) =>
      (types.find((t) => t.id === r.targetType)?.properties || [])
        .filter(
          (p) =>
            propertyControl(p.valueType) === "text" &&
            !p.refRelationProp &&
            p.valueType === item.valueType,
        )
        .map((p) => ({
          key: r.key + "." + p.key,
          label: r.label + " → " + p.label,
        })),
    );
  const titles = choiceTitles(references);
  function source(value: string) {
    const ref = value.includes(".");
    patch({
      valuePolicy: ref ? "strict" : value,
      refRelationProp: ref ? value : "",
      options: ref || value === "free" ? "" : item.options,
      comparison: "",
    });
  }
  return (
    <>
      <div className="row">
        <SelectField
          label="取值来源"
          {...bind(item.refRelationProp || item.valuePolicy || "free", source)}
        >
          <Options items={policies} />
          {!!titles.size && (
            <optgroup label="跟随关联对象">
              {Array.from(titles, ([key, title]) => (
                <option key={key} value={key}>
                  {title}
                </option>
              ))}
            </optgroup>
          )}
          {dynamic && !titles.has(item.refRelationProp) && (
            <option value={item.refRelationProp}>需重新选择关联</option>
          )}
        </SelectField>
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
function PropertySettings(props: PropertyEditor) {
  const { item: p, blueprint } = props;
  const field = fields(props);
  const control = propertyControl(p.valueType);
  const relation = control === "relation";
  const ordered = orderedProperty(p.valueType);
  return (
    <div className="stack">
      {relation &&
        select(
          "关联的主题类型",
          ...field("targetType"),
          blueprint.types.filter((t) => t.kind !== "record"),
          { empty: "请选择" },
        )}
      {ordered && <RangeFields key={p.ownerRelation} {...props} />}
      {control === "text" && <TextSettings {...props} />}
      <div className="row">
        {check("必填", ...field("required"))}
        {control && control !== "date" && check("可多选", ...field("multiple"))}
        {!ordered &&
          check(
            relation ? "作为适用对象" : "用作适用条件",
            ...field("applicability"),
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
        {...bind(item.instructions, (instructions) => patch({ instructions }))}
      />
      {check("必须有内容", item.required, (required) => patch({ required }))}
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
  const groups = groupByKey(schema.properties, (p) => p.label.trim());
  groups.delete("");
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
        (propertyControl(field.valueType) === "text" &&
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

type RowEditor = {
  hint?: string;
  sample?: ReactNode;
  rename(name: string): void;
  changeType(value: string): void;
  children: ReactNode;
};

type RowProps = ComponentProps<typeof RowTools> &
  RowEditor & {
    item: PropertyDef | ContentBlockDef;
    prefix: string;
    fullPage: boolean;
    jump(target: string): void;
  };

// Both modes share row keys and a single draft. A preview links back to the
// original input, including after a reorder.
function PageRow(props: RowProps) {
  const { item, index, size, move, hint, fullPage } = props;
  const [expanded, toggle] = useState(false);
  const property = "valueType" in item;
  const kind = property ? "属性" : "板块";
  const name = property ? item.label : item.title;
  const mode = property ? item.valueType : item.rule;
  const options = property ? kinds : rules;
  const Icon = propertyIcons[propertyControl(mode)] ?? Text;
  const id = props.prefix + "-" + index;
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
    placeholder: kind + "名称",
    ...bind(name, (value) => props.rename(value.replace(/[\r\n]/g, ""))),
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
            onClick={() => props.jump(id)}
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
                props.changeType(next);
                if (
                  property &&
                  (propertyControl(next) === "relation" ||
                    orderedProperty(next))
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
            <RowTools {...{ index, size, move }} />
          </>
        )}
      </div>
      <PropertyHint hint={hint} fieldKey={item.key} />
      {!property && (props.sample ?? <Skeleton rule={mode} />)}
      <div
        id={settingsId}
        className="blueprint-rules"
        hidden={!expanded || fullPage}
      >
        {expanded && props.children}
      </div>
    </div>
  );
}

// A type switch keeps identity and the common fields. Type-specific settings
// start from the Protobuf defaults, including any newly added settings.
function newProperty(key: string, valueType = "text", old?: PropertyDef) {
  return create(PropertyDefSchema, {
    key,
    valueType,
    valuePolicy: "free",
    label: old?.label,
    required: old?.required,
  });
}

type PreviewProps = {
  blueprint: Blueprint;
  workspace: WorkspaceProps;
  previewId: string;
  fullPage: boolean;
  edit(): void;
};
export function BlueprintFields(props: PreviewProps) {
  const { blueprint, workspace, previewId, fullPage, edit } = props;
  const { item, patch, types } = blueprint;
  const field = fields(blueprint);
  const sample = useBlueprintSample(workspace, item, fullPage);
  const hints = propertyHints(item, types);
  const pendingFocus = useRef("");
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
  function layout<T extends PropertyDef | ContentBlockDef>(
    kind: "property" | "block",
    rows: T[],
    write: (rows: T[]) => void,
    initial: (key: string) => T,
    editor: (item: T, patch: Binding<T>["patch"]) => RowEditor,
  ) {
    const property = kind === "property";
    const prefix = previewId + "-" + kind;
    const edits = editRows(rows, write, (index) => {
      pendingFocus.current = prefix + "-" + (index < 0 ? "add" : index);
    });
    function add() {
      edits.insert(
        initial("f_" + crypto.randomUUID().replaceAll("-", "").slice(0, 12)),
      );
    }
    return (
      <div
        className={property ? "property-list" : "section-list"}
        role="group"
        aria-label={property ? "页面属性" : "正文板块"}
      >
        {rows.map((item, index) => {
          const row = edits.at(index);
          return (
            <PageRow
              key={item.key}
              {...row}
              {...{ prefix, fullPage, jump }}
              {...editor(item, row.patch)}
            />
          );
        })}
        {!fullPage && (
          <AddRow id={prefix + "-add"} onClick={add}>
            {property ? "添加属性" : "添加板块"}
          </AddRow>
        )}
      </div>
    );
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
          {...bind(item.title, (title) => patch({ title }))}
        />
      )}
      {!item.title.trim() && !fullPage && (
        <small className="muted">先填写页面类型名称，再预览影响。</small>
      )}
      {sample.picker}
      {layout(
        "property",
        ...field("properties"),
        newProperty,
        (property, update) => ({
          hint: hints.get(property.key),
          rename: (label) => update({ label }),
          changeType: (valueType) =>
            update(newProperty(property.key, valueType, property)),
          children: (
            <PropertySettings
              item={property}
              patch={update}
              blueprint={blueprint}
            />
          ),
        }),
      )}
      {layout(
        "block",
        ...field("blocks"),
        (key) => create(ContentBlockDefSchema, { key, rule: "summary" }),
        (block, update) => ({
          sample: sample.content(block),
          rename: (title) => update({ title }),
          changeType: (rule) => update({ rule }),
          children: <SectionSettings item={block} patch={update} />,
        }),
      )}
      <div className="blueprint-options" hidden={fullPage}>
        <details>
          <summary>页面归类与组织方式</summary>
          <Identity {...{ item, patch }} />
        </details>
        <OrderedSets {...blueprint} />
        <QuestionFields {...blueprint} />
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
