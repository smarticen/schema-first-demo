import { create, fromJson, toJson } from "@bufbuild/protobuf";
import {
  FactSelectorSchema,
  type FactSelector,
} from "@client/metaschema/v1/facts_pb";
import {
  OrderedRangeSchema,
  type OrderedRange,
  type Point,
  type QuestionDef,
} from "@client/metaschema/v1/metaschema_pb";

// The form and source editor share the same identity. Preserve literal
// strings (including punctuation and case) and every dimension as a pair.
export function selection(
  topicId: string,
  ownerId: string,
  question: QuestionDef,
  primary: Point | undefined,
  values: Record<string, string>,
): FactSelector | undefined {
  if (!topicId || !ownerId || !primary || primary.kind !== question.primaryKind)
    return;
  if (primary.kind === "text" && !primary.text.trim()) return;
  if (primary.kind === "member" && !primary.memberId) return;
  const axes = question.axisIds.map((id) => ({ id, value: values[id] || "" }));
  if (axes.some(({ value }) => !value.trim())) return;
  return create(FactSelectorSchema, {
    topicId,
    questionId: question.id,
    ownerId,
    primary,
    axes,
  });
}

export function appendDeclaration(
  body: string,
  key: FactSelector,
  value: string,
  requires: string[],
  range?: OrderedRange,
) {
  if (!value.trim()) throw new Error("请填写这份原件记录的确切值");
  const fence = declarationBody(key, value, requires, range);
  return body + beforeFence(body) + fence;
}

function beforeFence(body: string) {
  if (!body || /\n[ \t]*\n$/.test(body)) return "";
  return /\n[ \t]*$/.test(body) ? "\n" : "\n\n";
}
export function sourceParagraphs(body: string) {
  return body
    .replaceAll("\r\n", "\n")
    .trim()
    .split(/\n[ \t]*\n(?:[ \t]*\n)*/);
}
export function declarationBody(
  key: FactSelector,
  value: string,
  requires: string[],
  range?: OrderedRange,
) {
  const opts = { useProtoFieldName: true };
  const source = toJson(FactSelectorSchema, key, opts) as Record<
    string,
    unknown
  >;
  if (key.topicId === "$page" && key.ownerId === key.topicId)
    source.owner_id = "$topic";
  if (range) {
    delete source.primary;
    source.ranges = [toJson(OrderedRangeSchema, range, opts)];
  }
  if (requires.length) source.requires = requires;
  source.value = value;
  return "```ares-facts\n" + JSON.stringify([source], null, 2) + "\n```";
}
export const isSourceBlock = (text: string) =>
  text.trimStart().startsWith("```ares-facts");

// Only a block we can round-trip exactly through the application's schema
// can be edited as a form. An unknown version, duplicate key, different
// serialization or multi-claim block remains untouched in the original.
export function editableClaim(paragraph: string) {
  const match = /^```ares-facts\n([\s\S]+)\n```$/.exec(paragraph);
  if (!match) return;
  try {
    const items: unknown = JSON.parse(match[1]!);
    if (!Array.isArray(items) || items.length !== 1) return;
    const { value, requires = [], ranges = [], ...selector } = items[0];
    if (
      typeof value !== "string" ||
      value.includes("\r") ||
      !Array.isArray(requires) ||
      !requires.every((p) => typeof p === "string" && /^p[1-9]\d*$/.test(p)) ||
      !Array.isArray(ranges) ||
      ranges.length > 1
    )
      return;
    if (selector.owner_id === "$topic" && selector.topic_id === "$page")
      selector.owner_id = "$page";
    const key = fromJson(FactSelectorSchema, selector);
    const range = ranges.length
      ? fromJson(OrderedRangeSchema, ranges[0])
      : undefined;
    if (
      !key.topicId ||
      !key.ownerId ||
      !key.questionId ||
      !!key.primary === !!range
    )
      return;
    const refs: string[] = requires;
    if (declarationBody(key, value, refs, range) !== paragraph) return;
    return { key, value, refs, range };
  } catch {
    return;
  }
}
type Segment = {
  from: number;
  to: number;
  prefix?: string;
  suffix?: string;
  claim?: NonNullable<ReturnType<typeof editableClaim>>;
  unknown?: boolean;
};

export function sourceSegments(raw: string) {
  const sections: Segment[] = [];
  let offset = 0;
  // Each gap remains a real editor even when empty. Adjacent cards
  // share a separator until someone inserts text between them.
  function gap(end: number, next: boolean) {
    const whole = raw.slice(offset, end);
    const left = offset ? (/^(?:\r?\n[ \t]*)\r?\n/.exec(whole)?.[0] ?? "") : "";
    const after = whole.slice(left.length);
    const right = next ? (/\r?\n[ \t]*\r?\n$/.exec(after)?.[0] ?? "") : "";
    sections.push({
      from: offset + left.length,
      to: end - right.length,
      prefix: offset && !left ? "\n\n" : "",
      suffix: next && !right ? "\n\n" : "",
    });
  }
  const fences =
    /(?:^|\r?\n[ \t]*\r?\n)(```ares-facts\r?\n[\s\S]*?\r?\n```)(?=\r?\n[ \t]*\r?\n|$)/g;
  for (const match of raw.matchAll(fences)) {
    const block = match[1]!;
    const from = match.index + match[0].length - block.length;
    gap(from, true);
    const claim = editableClaim(block);
    sections.push({ from, to: from + block.length, claim, unknown: !claim });
    offset = from + block.length;
  }
  gap(raw.length, false);
  return sections;
}
export function replaceSegment(raw: string, piece: Segment, next: string) {
  const { from, to, prefix = "", suffix = "" } = piece;
  return (
    raw.slice(0, from) + (next ? prefix + next + suffix : "") + raw.slice(to)
  );
}

export function sourceEvidence(body: string) {
  const paragraphs = sourceParagraphs(body);
  const samples = new Map<string, string>();
  for (const { claim } of sourceSegments(body)) {
    for (const ref of claim?.refs ?? []) {
      const text = paragraphs[Number(ref.slice(1)) - 1];
      samples.set(ref, text && !isSourceBlock(text) ? text : "");
    }
  }
  return samples;
}
export function changedEvidence(
  current: Map<string, string>,
  checked: Map<string, string>,
) {
  return [...current].flatMap(([ref, text]) => {
    const previous = checked.get(ref);
    return !text || previous !== text ? [{ ref, text, previous }] : [];
  });
}
