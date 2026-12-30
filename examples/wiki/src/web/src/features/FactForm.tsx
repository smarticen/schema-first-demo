import type { Ref } from "react";
import { useId, useState } from "react";
import { create } from "@bufbuild/protobuf";
import { useQuery } from "@connectrpc/connect-query";
import { Plus, Search } from "lucide-react";
import { readPublishedPage } from "@gen/wiki/v1/wiki-WikiService_connectquery";
import {
  PointSchema,
  type MetaSchema,
  type OrderedRange,
  type OrderedSet,
  type QuestionDef,
} from "@gen/metaschema/v1/metaschema_pb";
import type { FactSelector } from "@gen/metaschema/v1/facts_pb";
import type { WorkspaceInfo } from "../app/workspace";
import { draftRange, matchesLink } from "../data/orderDraft";
import { RelatedOwner } from "./RelatedOwner";
import {
  choiceTitles,
  questionHints,
  questionTitle,
} from "../data/questionTitle";
import {
  attributeValues,
  eligibleMembers,
  permittedRange,
  rangeMembers,
} from "../data/attributeValues";
import { literalInput } from "../data/questionCriteria";
import { isSourceBlock, selection, sourceParagraphs } from "../data/facts";
import { OwnerPicker, useOwner } from "./OrderedSets";
import { Endpoint } from "./RangeFields";
import "../styles/blueprint.css";

type Original = {
  body: string;
  boundType?: string;
};
type Props = {
  info: WorkspaceInfo;
  original?: Original;
  choose: (
    key: FactSelector,
    value: string,
    refs: string[],
    range?: OrderedRange,
  ) => void;
  reset?: () => void;
  schemaId?: string;
  submitButton?: Ref<HTMLButtonElement>;
  busy?: boolean;
};
type Context = Props & { schema: MetaSchema; question: QuestionDef };

export function FactForm(props: Props) {
  const { info, original, reset } = props;
  const [id, set] = useState("");
  const types = info.governance.published.filter(
    (t) =>
      (!props.schemaId || t.id === props.schemaId) && t.questions.length > 0,
  );
  const groups = types.map((t) => ({ type: t, hints: questionHints(t) }));
  const group = groups.find(({ type }) =>
    type.questions.some((q) => q.id === id),
  );
  const schema = group?.type;
  const hint = group?.hints.get(id);
  const question = schema?.questions.find((q) => q.id === id);
  if (!types.length) return null;
  return (
    <div className="fact-form">
      <label className="control">
        {original ? "按已发布问题登记原文" : "要查什么"}
        <select
          className="input"
          value={id}
          onChange={(e) => {
            set(e.target.value);
            reset?.();
          }}
        >
          <option value="">选择一个问题</option>
          {groups.map(({ type: t, hints }) => (
            <optgroup key={t.id} label={t.title}>
              {t.questions.map((q) => (
                <option key={q.id} value={q.id}>
                  {questionTitle(q, hints.get(q.id))}
                </option>
              ))}
            </optgroup>
          ))}
        </select>
      </label>
      {question?.meaning && question.meaning !== question.label && (
        <small className="question-meaning">完整问句　{question.meaning}</small>
      )}
      {hint && <small className="question-meaning">{hint}</small>}
      {question && schema && (
        <Subject key={id} {...props} schema={schema} question={question} />
      )}
    </div>
  );
}

function Subject(props: Context) {
  const { info, schema, original, question, reset } = props;
  const [id, pick] = useState("");
  const [self, bind] = useState(false);
  const [linked, link] = useState("");
  const found = useOwner({ id, space: info.id, pages: info.pages });
  const current = found?.schemaId === schema.id ? found : undefined;
  const relation = schema.properties.find(
    (f) => f.key === question.ownerRelation && f.valueType === "relation",
  );
  const choices = [
    ...new Set(attributeValues(current?.attributes[question.ownerRelation])),
  ];
  const target = choices.includes(linked) ? linked : "";
  const lookup = useQuery(
    readPublishedPage,
    { spaceId: info.id, pageKey: target },
    { enabled: !!target, gcTime: 0, retry: false },
  );
  const owner =
    !lookup.isError &&
    matchesLink(lookup.data, target, relation?.targetType || "")
      ? lookup.data
      : undefined;
  const topicId = self ? "$page" : current?.topicId || "";
  const ownerId = question.ownerRelation ? owner?.topicId || "" : topicId;
  const setDef =
    question.primaryKind === "member"
      ? info.governance.published
          .flatMap((t) => t.orderedSets)
          .find((x) => x.ownerId === ownerId && x.id === question.orderedSetId)
      : undefined;
  const allowSelf =
    original?.boundType === schema.id &&
    !question.ownerRelation &&
    question.primaryKind !== "member";
  return (
    <>
      <div className="control">
        主题 · {schema.title}
        {!self && (
          <OwnerPicker
            label="主题"
            space={info.id}
            targetType={schema.id}
            pages={info.pages}
            types={info.governance.published}
            id={id}
            locked={false}
            pick={(next) => {
              pick(next);
              link("");
              reset?.();
            }}
          />
        )}
        {allowSelf && (
          <label className="check">
            <input
              type="checkbox"
              checked={self}
              onChange={(e) => {
                bind(e.target.checked);
                reset?.();
              }}
            />
            使用这份原稿将生成的唯一主题
          </label>
        )}
      </div>
      {topicId && question.ownerRelation && (
        <RelatedOwner
          key={topicId}
          info={info}
          choices={choices}
          label={
            choiceTitles(schema.properties).get(question.ownerRelation) ||
            "所属对象"
          }
          targetType={relation?.targetType || ""}
          selected={target}
          choose={(key) => {
            link(key);
            reset?.();
          }}
        />
      )}
      {target && !owner && !lookup.isPending && (
        <small role="alert">选中的关联对象已失效或不可用，请重新选择。</small>
      )}
      {topicId && ownerId && (
        <Conditions
          {...props}
          key={JSON.stringify([
            topicId,
            ownerId,
            schema.id,
            schema.version.toString(),
            setDef?.branches.map((b) => [b.id, b.revision]),
          ])}
          setDef={setDef}
          topicId={topicId}
          ownerId={ownerId}
          attributes={owner?.attributes || {}}
        />
      )}
    </>
  );
}

type Fields = Context & {
  topicId: string;
  ownerId: string;
  attributes: Record<string, string>;
  setDef?: OrderedSet;
};
function Conditions(props: Fields) {
  const {
    question: q,
    schema,
    setDef,
    topicId,
    ownerId,
    original,
    choose,
    reset,
    attributes,
  } = props;
  const prefix = useId();
  const titles = choiceTitles(schema.properties);
  const [dims, set] = useState<Record<string, string>>({});
  const [member, select] = useState("");
  const [line, branch] = useState("");
  const [range, update] = useState<OrderedRange>();
  const [value, change] = useState("");
  const [checked, requireRefs] = useState(new Map<string, string>());
  const paragraphs = sourceParagraphs(original?.body ?? "");
  const refs = [...checked.keys()];
  const stale = refs.some(
    (ref) => checked.get(ref) !== paragraphs[Number(ref.slice(1)) - 1],
  );
  const [showRange, toggle] = useState(false);
  const b = setDef?.branches.find((x) => x.id === line);
  const main = schema.properties.find((p) => p.key === q.primaryField);
  const registered = eligibleMembers(main, setDef, b);
  const effective = showRange && range ? rangeMembers(setDef, range) : [];
  const selected = showRange
    ? permittedRange(main, setDef, b, range)
      ? effective[0]?.id
      : undefined
    : registered.find((m) => m.id === member)?.id;
  const text = (id: string) => (Object.hasOwn(dims, id) ? dims[id] || "" : "");
  const required =
    q.primaryKind === "text" ? [q.primaryField, ...q.axisIds] : q.axisIds;
  const fields = new Map(
    required.map((id) => {
      const field = schema.properties.find((p) => p.key === id);
      return [
        id,
        { field, ...literalInput(field, text(id), attributes) },
      ] as const;
    }),
  );
  const primary = create(PointSchema, {
    kind: q.primaryKind,
    ...(q.primaryKind === "text" ? { text: text(q.primaryField) } : {}),
    ...(b && setDef
      ? {
          memberId: selected || "",
          branchId: b.id,
          revision: b.revision,
          setId: setDef.id,
        }
      : {}),
  });
  const key = required.every((id) => fields.get(id)?.valid)
    ? selection(topicId, ownerId, q, primary, dims)
    : undefined;
  const input = (id: string) => {
    const { field: f, options, error } = fields.get(id)!;
    return (
      <label key={id} className="control">
        {titles.get(id) || id}
        <input
          className="input"
          list={prefix + id}
          aria-label={titles.get(id) || id}
          aria-invalid={!!error}
          aria-describedby={error ? prefix + "hint-" + id : undefined}
          value={text(id)}
          type={f?.valueType === "date" ? "date" : "text"}
          autoComplete="off"
          autoCapitalize="off"
          spellCheck={false}
          placeholder="按原文精确填写"
          onChange={(e) => {
            set({ ...dims, [id]: e.target.value });
            reset?.();
          }}
        />
        <datalist id={prefix + id}>
          {options.map((v) => (
            <option key={v} value={v} />
          ))}
        </datalist>
        {error && (
          <small role="alert" id={prefix + "hint-" + id}>
            {error}
          </small>
        )}
      </label>
    );
  };
  return (
    <>
      {q.primaryKind === "text" && input(q.primaryField)}
      {q.primaryKind === "member" && (
        <>
          <label className="control">
            {setDef?.label || "顺序清单"}
            <select
              className="input"
              value={line}
              onChange={(e) => {
                const next = setDef?.branches.find(
                  (x) => x.id === e.target.value,
                );
                branch(e.target.value);
                select("");
                update(next && setDef ? draftRange(setDef, next) : undefined);
                reset?.();
              }}
            >
              <option value="">
                {setDef ? "选择分支" : "未找到该对象的清单"}
              </option>
              {setDef?.branches.map((b) => (
                <option key={b.id} value={b.id}>
                  {b.label}
                </option>
              ))}
            </select>
          </label>
          {b && !registered.length && (
            <small role="alert">这个分支没有符合问题范围的成员。</small>
          )}
          {b && original && (
            <label className="check">
              <input
                type="checkbox"
                checked={showRange}
                onChange={(e) => toggle(e.target.checked)}
              />
              原文明确给出了区间
            </label>
          )}
          {b && !showRange && (
            <label className="control">
              成员
              <select
                className="input"
                value={member}
                onChange={(e) => {
                  select(e.target.value);
                  reset?.();
                }}
              >
                <option value="">选择已登记成员</option>
                {registered.map((m) => (
                  <option key={m.id} value={m.id}>
                    {m.label}
                  </option>
                ))}
              </select>
            </label>
          )}
          {b && showRange && range && (
            <div className="stack">
              <Endpoint range={range} branch={b} side="lower" patch={update} />
              <Endpoint range={range} branch={b} side="upper" patch={update} />
              <small>
                {effective.length
                  ? "覆盖 " + effective.map((m) => m.label).join("、")
                  : "这个区间没有有效成员"}
              </small>
              {!!effective.length && !selected && (
                <small role="alert">
                  原文区间超出了这个问题的范围，请核对全部端点。
                </small>
              )}
            </div>
          )}
        </>
      )}
      {q.axisIds.map(input)}
      {original && (
        <>
          <label className="control">
            原文记录的值
            <input
              className="input"
              value={value}
              placeholder="例如，默认关闭"
              onChange={(e) => change(e.target.value)}
            />
          </label>
          {stale && (
            <small role="alert">
              已选原文有变化，请重新勾选依据。
              <button
                type="button"
                className="text-link"
                onClick={() => requireRefs(new Map())}
              >
                清空选择
              </button>
            </small>
          )}
          {original.body.trim() && (
            <details>
              <summary>
                同时需要的原文段落{refs.length ? " · " + refs.length : ""}
              </summary>
              {paragraphs.map((body, i) => {
                const ref = "p" + (i + 1);
                return (
                  !isSourceBlock(body) && (
                    <label key={ref} className="check">
                      <input
                        type="checkbox"
                        checked={checked.get(ref) === body}
                        onChange={(e) => {
                          const next = new Map(checked);
                          if (e.target.checked) next.set(ref, body);
                          else next.delete(ref);
                          requireRefs(next);
                        }}
                      />
                      第 {i + 1} 段 · {body.slice(0, 52)}
                    </label>
                  )
                );
              })}
            </details>
          )}
        </>
      )}
      <button
        type="button"
        className="btn btn-outline"
        ref={props.submitButton}
        disabled={props.busy || !key || stale || (!!original && !value.trim())}
        onClick={() => {
          if (key) {
            choose(key, value, refs, showRange ? range : undefined);
            change("");
            requireRefs(new Map());
          }
        }}
      >
        {original ? (
          <>
            <Plus size={15} /> 插入原文声明
          </>
        ) : (
          <>
            <Search size={15} /> 查询完整依据
          </>
        )}
      </button>
    </>
  );
}
