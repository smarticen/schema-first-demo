import { ui } from "@client/pages/actions";
import { AddRow, InputField, RemoveRow } from "../components/controls";
import {
  bind,
  checklist,
  fields,
  editRows,
  select,
  type Blueprint,
  type Row,
} from "./draftFields";
import {
  propertyControl,
  orderedProperty,
  literalProperty,
} from "@client/wiki/rules";
import { create } from "@bufbuild/protobuf";
import { CircleHelp } from "lucide-react";
import {
  QuestionDefSchema,
  type MetaSchema,
  type PropertyDef,
  type QuestionDef,
} from "@client/metaschema/v1/metaschema_pb";
import { freshKey } from "../data/orderDraft";
import {
  choiceTitles,
  relationTitles,
  questionHints,
  questionTitle,
} from "../data/questionTitle";

type QuestionProps = Row<QuestionDef> & {
  schema: MetaSchema;
  hint?: string;
  live?: QuestionDef;
};
function primary(field?: PropertyDef): Partial<QuestionDef> {
  const member = field && orderedProperty(field.valueType);
  const ownerRelation = member
    ? field.ownerRelation
    : field?.refRelationProp.split(".")[0];
  return {
    primaryKind: member ? "member" : field ? "text" : "none",
    primaryField: field?.key || "",
    orderedSetId: member ? field.orderedSetId : "",
    ...(member || ownerRelation ? { ownerRelation } : {}),
  };
}
function Question(props: QuestionProps) {
  const { item: q, schema, live, patch: change, remove, hint } = props;
  const field = fields(props);
  const axis = checklist(...field("axisIds"), !!live);
  const meaning = live && (live.meaning || live.label);
  const titles = choiceTitles(schema.properties);
  const main = schema.properties.filter(
    (f) =>
      propertyControl(f.valueType) === "text" || orderedProperty(f.valueType),
  );
  const axes = schema.properties.filter(
    (f) =>
      f.key !== q.primaryField &&
      literalProperty(f.valueType) &&
      (!f.refRelationProp ||
        f.refRelationProp.split(".")[0] === q.ownerRelation),
  );
  const missing = q.axisIds.filter((key) => !axes.some((f) => f.key === key));
  const selected = main.find((f) => f.key === q.primaryField);
  const options = new Map(
    main.map((f) => [
      f.key,
      titles.get(f.key) +
        " · " +
        (orderedProperty(f.valueType) ? "有序成员" : "精确文本"),
    ]),
  );
  const locked = !!live;
  function setMain(key: string) {
    change({
      ...primary(main.find((f) => f.key === key)),
      axisIds: q.axisIds.filter((id) => id !== key),
    });
  }
  return (
    <section className="question">
      <div className="bar">
        <CircleHelp size={16} />
        <input
          aria-label="问题名称"
          className="input grow"
          placeholder="例如，是否支持多人协作？"
          {...bind(...field("label"))}
        />
        <RemoveRow size={15} label="移除问题" onClick={remove} />
      </div>
      {hint && (
        <small className="question-meaning">
          与已有问题同名，请核对是否可以共用。当前问题适用于{hint}
        </small>
      )}
      {live ? (
        <div className="question-meaning">
          <small>已发布的完整问句</small>
          <span>{meaning}</span>
          {q.meaning &&
            q.meaning !== meaning &&
            ui.plain("恢复原问句", () => change({ meaning }))}
        </div>
      ) : (
        <InputField
          label="完整问句"
          aria-label="完整问句"
          placeholder={q.label || "留空时使用问题名称"}
          {...bind(...field("meaning"))}
        >
          <small>
            留空时沿用首次发布时的问题名称。发布后问句固定，可以另取简称。
          </small>
        </InputField>
      )}
      <div className="row">
        {select("主条件", q.primaryField, setMain, options, {
          empty: "明确无主条件",
          missing: "原属性已移除",
          disabled: locked,
        })}
        {select(
          "问题所属对象",
          ...field("ownerRelation"),
          relationTitles(schema, titles),
          {
            empty: "主题自身",
            missing: "原关联已移除",
            disabled:
              locked ||
              q.primaryKind === "member" ||
              !!selected?.refRelationProp,
          },
        )}
      </div>
      {!!axes.length && (
        <div className="question-axes" role="group" aria-label="附加条件">
          <span>同时满足</span>
          {axes.map(({ key }) => axis(key, titles.get(key)!))}
        </div>
      )}
      {!!missing.length && (
        <small role="alert">
          已选附加条件中有属性发生变化。
          {!live &&
            ui.plain("移除失效条件", () =>
              change({
                axisIds: q.axisIds.filter((id) => !missing.includes(id)),
              }),
            )}
        </small>
      )}
      {live && (
        <small className="muted">
          改名只影响显示。问句或条件变化时，请另建问题并核对旧声明的去向。
        </small>
      )}
    </section>
  );
}

export function QuestionFields(props: Blueprint) {
  const { item, published, types } = props;
  const live = published.find((t) => t.id === item.id);
  const fixed = new Map(
    published.flatMap((t) => t.questions).map((q) => [q.id, q]),
  );
  const questions = item.questions;
  const field = fields(props);
  const { insert, at } = editRows(...field("questions"));
  const add = () =>
    insert(create(QuestionDefSchema, { id: freshKey(), primaryKind: "none" }));
  const hints = questionHints(item);
  const existing = live && questionHints(live);
  const removed =
    live?.questions.filter((old) => !questions.some((q) => q.id === old.id)) ||
    [];
  const shared = types
    .filter((t) => t.id !== item.id)
    .flatMap((t) => {
      const hints = questionHints(t);
      return t.questions.map((q) => ({
        q,
        type: t.title,
        hint: hints.get(q.id),
      }));
    });
  return (
    <>
      <h3 className="field-title">可确定回答的问题</h3>
      <p className="field-help">
        每个问题在空间内只登记一次。来源必须写明对象、完整条件和原值。
      </p>
      {!!shared.length && (
        <details className="shared-questions">
          <summary>已有 {shared.length} 个其他类型的问题可引用</summary>
          {shared.map(({ q, type, hint }) => (
            <div key={q.id}>
              {questionTitle(q, hint)}
              <small>{type}</small>
            </div>
          ))}
        </details>
      )}
      {removed.map((old) => (
        <div className="question-removed" key={old.id}>
          <span>将移除「{questionTitle(old, existing?.get(old.id))}」</span>
          {ui.plain("恢复问题", () =>
            insert(old, live?.questions.indexOf(old)),
          )}
          <small>
            原声明若仍有效，先处理引用。发布后同名重建也不能沿用原标识。
          </small>
        </div>
      ))}
      {questions.map((q, i) => (
        <Question
          key={q.id}
          schema={item}
          hint={hints.get(q.id)}
          live={fixed.get(q.id)}
          {...at(i)}
        />
      ))}
      <AddRow onClick={add}>新增问题</AddRow>
    </>
  );
}
