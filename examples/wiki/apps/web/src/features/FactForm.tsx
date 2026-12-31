import { ui } from "@client/pages/actions";
import { InputField, SelectField } from "../components/controls";
import { select, check, bind, suggestions } from "./draftFields";
import { propertyControl } from "@client/wiki/rules";
import { useId, useState, type Ref } from "react";
import { create } from "@bufbuild/protobuf";
import { useQuery } from "@connectrpc/connect-query";
import { Plus, Search } from "lucide-react";
import { readPublishedPage } from "@client/wiki/v1/wiki-WikiService_connectquery";
import {
  PointSchema,
  type MetaSchema,
  type OrderedRange,
  type OrderedSet,
  type QuestionDef,
} from "@client/metaschema/v1/metaschema_pb";
import type { FactSelector } from "@client/metaschema/v1/facts_pb";
import type { WorkspaceInfo } from "../app/workspace";
import { draftRange, matchesLink, ownerType } from "../data/orderDraft";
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
import { RangeBounds } from "./RangeFields";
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
  const [id, set] = useCriteria("", reset);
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
      <SelectField
        label={original ? "按已发布问题登记原文" : "要查什么"}
        {...bind(id, set)}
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
      </SelectField>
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

// Changing a query condition invalidates the previous answer. Source-only
// controls (the quote and its paragraph references) do not affect that answer.
function useCriteria<T>(initial: T, reset?: () => void) {
  const [value, set] = useState(initial);
  return [
    value,
    (next: T) => {
      set(next);
      reset?.();
    },
  ] as const;
}
function Subject(props: Context) {
  const { info, schema, original, question, reset } = props;
  const [id, pick] = useState("");
  const [self, chooseSelf] = useCriteria(false, reset);
  const [linked, link] = useCriteria("", reset);
  const picker = {
    id,
    space: info.id,
    pages: info.pages,
    types: info.governance.published,
  };
  const found = useOwner(picker);
  const current = found?.schemaId === schema.id ? found : undefined;
  const targetType = question.ownerRelation ? ownerType(question, schema) : "";
  const choices = [
    ...new Set(attributeValues(current?.attributes[question.ownerRelation])),
  ];
  const target = choices.includes(linked) ? linked : "";
  // Resolve redirects independently before accepting the selected canonical key.
  const lookup = useQuery(
    readPublishedPage,
    { spaceId: info.id, pageKey: target },
    { enabled: !!target, gcTime: 0, retry: false },
  );
  const owner =
    !lookup.isError && matchesLink(lookup.data, target, targetType)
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
            {...picker}
            targetType={schema.id}
            pick={(next) => {
              pick(next);
              link("");
            }}
          />
        )}
        {allowSelf && check("使用这份原稿将生成的唯一主题", self, chooseSelf)}
      </div>
      {topicId && question.ownerRelation && (
        <RelatedOwner
          key={topicId}
          {...{ info, choices, targetType }}
          label={
            choiceTitles(schema.properties).get(question.ownerRelation) ||
            "所属对象"
          }
          selected={target}
          retrySelected={lookup.isError ? lookup.refetch : undefined}
          choose={link}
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
          {...{ setDef, topicId, ownerId }}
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
  const { question: q, schema, setDef, topicId, ownerId, original } = props;
  const prefix = useId();
  const titles = choiceTitles(schema.properties);
  const [dims, set] = useCriteria<Record<string, string>>({}, props.reset);
  const [member, selectMember] = useCriteria("", props.reset);
  const [range, update] = useState<OrderedRange>();
  const [value, change] = useState("");
  const [checked, requireRefs] = useState(new Map<string, string>());
  const paragraphs = sourceParagraphs(original?.body ?? "");
  const refs = [...checked.keys()];
  const stale = refs.some(
    (ref) => checked.get(ref) !== paragraphs[Number(ref.slice(1)) - 1],
  );
  const [showRange, toggle] = useState(false);
  const b = setDef?.branches.find((x) => x.id === range?.branchId);
  function chooseBranch(id: string) {
    const branch = setDef?.branches.find((x) => x.id === id);
    update(branch && setDef ? draftRange(setDef, branch) : undefined);
    selectMember("");
  }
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
  const fields = required.map((id) => {
    const field = schema.properties.find((p) => p.key === id);
    const value = text(id);
    return {
      id,
      value,
      label: titles.get(id) || id,
      type: propertyControl(field?.valueType) === "date" ? "date" : "text",
      ...literalInput(field, value, props.attributes),
    };
  });
  const primary = create(PointSchema, {
    kind: q.primaryKind,
    text: q.primaryKind === "text" ? text(q.primaryField) : undefined,
    memberId: selected,
    branchId: b?.id,
    revision: b?.revision,
    setId: b && setDef?.id,
  });
  const key = fields.every((f) => f.valid)
    ? selection(topicId, ownerId, q, primary, dims)
    : undefined;
  function reference(ref: string, body: string, include: boolean) {
    const next = new Map(checked);
    if (include) next.set(ref, body);
    else next.delete(ref);
    requireRefs(next);
  }
  const Icon = original ? Plus : Search;
  return (
    <>
      {q.primaryKind === "member" && (
        <>
          {select(
            setDef?.label || "顺序清单",
            range?.branchId || "",
            chooseBranch,
            setDef?.branches,
            { empty: setDef ? "选择分支" : "未找到该对象的清单" },
          )}
          {b && !registered.length && (
            <small role="alert">这个分支没有符合问题范围的成员。</small>
          )}
          {b && original && check("原文明确给出了区间", showRange, toggle)}
          {b &&
            !showRange &&
            select("成员", member, selectMember, registered, {
              empty: "选择已登记成员",
            })}
          {b && showRange && range && (
            <div className="stack">
              <RangeBounds range={range} branch={b} patch={update} />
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
      {fields.map(({ id, label, value, options, error, type }) => {
        const list = prefix + id;
        const hint = error ? prefix + "hint-" + id : undefined;
        return (
          <InputField
            key={id}
            {...{ label, list, type }}
            aria-label={label}
            aria-invalid={!!error}
            aria-describedby={hint}
            autoComplete="off"
            autoCapitalize="off"
            spellCheck={false}
            placeholder="按原文精确填写"
            {...bind(value, (v) => set({ ...dims, [id]: v }))}
          >
            {suggestions(list, options)}
            {error && (
              <small role="alert" id={hint}>
                {error}
              </small>
            )}
          </InputField>
        );
      })}
      {original && (
        <>
          <InputField
            label="原文记录的值"
            placeholder="例如，默认关闭"
            {...bind(value, change)}
          />
          {stale && (
            <small role="alert">
              已选原文有变化，请重新勾选依据。
              {ui.link("清空选择", () => requireRefs(new Map()))}
            </small>
          )}
          {original.body.trim() && (
            <details>
              <summary>
                同时需要的原文段落{refs.length ? " · " + refs.length : ""}
              </summary>
              {paragraphs.map((body, i) => {
                const ref = "p" + (i + 1);
                if (isSourceBlock(body)) return null;
                return check(
                  "第 " + (i + 1) + " 段 · " + body.slice(0, 52),
                  checked.get(ref) === body,
                  (include) => reference(ref, body, include),
                  false,
                  ref,
                );
              })}
            </details>
          )}
        </>
      )}
      {ui.outline(
        <>{original ? "插入原文声明" : "查询完整依据"}</>,
        () => {
          if (key) {
            props.choose(key, value, refs, showRange ? range : undefined);
            change("");
            requireRefs(new Map());
          }
        },
        {
          icon: Icon,
          ref: props.submitButton,
          disabled:
            props.busy || !key || stale || (!!original && !value.trim()),
        },
      )}
    </>
  );
}
