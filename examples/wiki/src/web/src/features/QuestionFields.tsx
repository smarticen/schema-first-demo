import { create } from "@bufbuild/protobuf";
import { CircleHelp, Plus, Trash2 } from "lucide-react";
import {
  QuestionDefSchema,
  type MetaSchema,
  type PropertyDef,
  type QuestionDef,
} from "@gen/metaschema/v1/metaschema_pb";
import { freshKey, reorder, updateAt } from "../data/orderDraft";
import {
  choiceTitles,
  questionHints,
  questionTitle,
} from "../data/questionTitle";

type QuestionProps = {
  q: QuestionDef;
  schema: MetaSchema;
  hint?: string;
  live?: QuestionDef;
  change: (v: Partial<QuestionDef>) => void;
  remove: () => void;
};
function primary(field: PropertyDef | undefined): Partial<QuestionDef> {
  if (!field)
    return { primaryKind: "none", primaryField: "", orderedSetId: "" };
  if (field.valueType === "text")
    return {
      primaryKind: "text",
      primaryField: field.key,
      orderedSetId: "",
      ...(field.refRelationProp
        ? { ownerRelation: field.refRelationProp.split(".")[0] }
        : {}),
    };
  return {
    primaryKind: "member",
    primaryField: field.key,
    orderedSetId: field.orderedSetId,
    ownerRelation: field.ownerRelation,
  };
}
function Question({ q, schema, live, change, remove, hint }: QuestionProps) {
  const meaning = live && (live.meaning || live.label);
  const titles = choiceTitles(schema.properties);
  const refs = schema.properties.filter(
    (f) => f.valueType === "relation" && f.targetType,
  );
  const main = schema.properties.filter((f) =>
    ["text", "ordered_set", "range"].includes(f.valueType),
  );
  const axes = schema.properties.filter(
    (f) =>
      f.key !== q.primaryField &&
      ["text", "date"].includes(f.valueType) &&
      (!f.refRelationProp ||
        f.refRelationProp.split(".")[0] === q.ownerRelation),
  );
  const missing = q.axisIds.filter((key) => !axes.some((f) => f.key === key));
  const selected = main.find((f) => f.key === q.primaryField);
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
          value={q.label}
          onChange={(e) => change({ label: e.target.value })}
        />
        <button
          type="button"
          className="icon-btn"
          aria-label="移除问题"
          onClick={remove}
        >
          <Trash2 size={15} />
        </button>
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
          {q.meaning && q.meaning !== meaning && (
            <button
              type="button"
              className="plain-action"
              onClick={() => change({ meaning })}
            >
              恢复原问句
            </button>
          )}
        </div>
      ) : (
        <label className="control">
          完整问句
          <input
            aria-label="完整问句"
            className="input"
            value={q.meaning}
            placeholder={q.label || "留空时使用问题名称"}
            onChange={(e) => change({ meaning: e.target.value })}
          />
          <small>
            留空时沿用首次发布时的问题名称。发布后问句固定，可以另取简称。
          </small>
        </label>
      )}
      <div className="row">
        <label className="control">
          主条件
          <select
            className="input"
            value={q.primaryField}
            disabled={!!live}
            onChange={(e) => setMain(e.target.value)}
          >
            <option value="">明确无主条件</option>
            {main.map((f) => (
              <option value={f.key} key={f.key}>
                {titles.get(f.key)} ·{" "}
                {f.valueType === "text" ? "精确文本" : "有序成员"}
              </option>
            ))}
            {q.primaryField && !selected && (
              <option value={q.primaryField}>原属性已移除</option>
            )}
          </select>
        </label>
        <label className="control">
          问题所属对象
          <select
            className="input"
            value={q.ownerRelation}
            disabled={
              !!live ||
              q.primaryKind === "member" ||
              !!selected?.refRelationProp
            }
            onChange={(e) => change({ ownerRelation: e.target.value })}
          >
            <option value="">主题自身</option>
            {refs.map((r) => (
              <option value={r.key} key={r.key}>
                {titles.get(r.key)}
              </option>
            ))}
            {q.ownerRelation &&
              !refs.some((r) => r.key === q.ownerRelation) && (
                <option value={q.ownerRelation}>原关联已移除</option>
              )}
          </select>
        </label>
      </div>
      {!!axes.length && (
        <div className="question-axes" role="group" aria-label="附加条件">
          <span>同时满足</span>
          {axes.map((f) => (
            <label className="check" key={f.key}>
              <input
                type="checkbox"
                checked={q.axisIds.includes(f.key)}
                disabled={!!live}
                onChange={(e) =>
                  change({
                    axisIds: e.target.checked
                      ? [...q.axisIds, f.key]
                      : q.axisIds.filter((id) => id !== f.key),
                  })
                }
              />
              {titles.get(f.key)}
            </label>
          ))}
        </div>
      )}
      {!!missing.length && (
        <small role="alert">
          已选附加条件中有属性发生变化。
          {!live && (
            <button
              className="plain-action"
              type="button"
              onClick={() =>
                change({
                  axisIds: q.axisIds.filter((id) => !missing.includes(id)),
                })
              }
            >
              移除失效条件
            </button>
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

type EditorProps = {
  item: MetaSchema;
  published: MetaSchema[];
  types: MetaSchema[];
  patch: (v: Partial<MetaSchema>) => void;
};
export function QuestionFields({ item, published, types, patch }: EditorProps) {
  const live = published.find((t) => t.id === item.id);
  const fixed = new Map(
    published.flatMap((t) => t.questions).map((q) => [q.id, q]),
  );
  const questions = item.questions;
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
          <button
            type="button"
            className="plain-action"
            onClick={() => {
              const restored = questions.slice();
              restored.splice(
                live?.questions.indexOf(old) ?? restored.length,
                0,
                old,
              );
              patch({ questions: restored });
            }}
          >
            恢复问题
          </button>
          <small>
            原声明若仍有效，先处理引用。发布后同名重建也不能沿用原标识。
          </small>
        </div>
      ))}
      {questions.map((q, i) => (
        <Question
          q={q}
          key={q.id}
          schema={item}
          hint={hints.get(q.id)}
          live={fixed.get(q.id)}
          change={(v) =>
            patch({ questions: updateAt(questions, i, { ...q, ...v }) })
          }
          remove={() => patch({ questions: reorder(questions, i) })}
        />
      ))}
      <button
        type="button"
        className="plain-action secondary"
        onClick={() =>
          patch({
            questions: [
              ...questions,
              create(QuestionDefSchema, {
                id: freshKey(),
                primaryKind: "none",
              }),
            ],
          })
        }
      >
        <Plus size={15} />
        新增问题
      </button>
    </>
  );
}
