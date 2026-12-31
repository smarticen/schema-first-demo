import { propertyControl } from "@client/wiki/rules";
import type { MetaSchema, QuestionDef } from "@client/metaschema/v1/metaschema_pb";

// The display label can be edited. Answers always refer to this proposition.
export function questionTitle(
  q: Pick<QuestionDef, "label" | "meaning">,
  hint?: string,
) {
  const name =
    q.meaning && q.label !== q.meaning ? q.label + " · " + q.meaning : q.label;
  return hint ? name + " · " + hint : name;
}

export function repeated(values: string[]) {
  const seen = new Set<string>();
  const duplicates = new Set<string>();
  for (const value of values) {
    if (seen.has(value)) duplicates.add(value);
    else seen.add(value);
  }
  return duplicates;
}

// Keep the visible name for unambiguous choices. Equal display names need
// the stable identity that the form actually submits.
export function choiceTitles(
  rows: readonly { key: string; label: string }[],
  prefix = "编号 ",
) {
  const title = (row: { key: string; label: string }) => row.label || row.key;
  const same = repeated(rows.map(title));
  return new Map(
    rows.map((row) => {
      const name = title(row);
      return [
        row.key,
        same.has(name) ? name + " · " + prefix + row.key : name,
      ] as const;
    }),
  );
}

// A friendly title is not an identity. Distinguish homonyms first by their
// definition. If that still leaves two identical choices, show the stable ID.
export function questionHints(
  schema: Pick<MetaSchema, "questions" | "properties">,
) {
  const { questions, properties } = schema;
  const hints = new Map<string, string>();
  const ambiguous = repeated(questions.map((q) => questionTitle(q)));
  if (!ambiguous.size) return hints;
  const labels = new Map(properties.map((f) => [f.key, f.label]));
  const label = (key: string) => labels.get(key) || key;
  for (const q of questions) {
    if (!ambiguous.has(questionTitle(q))) continue;
    const parts = [
      q.ownerRelation ? "关联" + label(q.ownerRelation) : "主题自身",
      q.primaryField ? "主条件为" + label(q.primaryField) : "无主条件",
    ];
    if (q.axisIds.length)
      parts.push("同时满足" + q.axisIds.slice().sort().map(label).join("、"));
    hints.set(q.id, parts.join(" · "));
  }
  const display = (q: QuestionDef) => questionTitle(q, hints.get(q.id));
  const identical = repeated(questions.map(display));
  for (const q of questions) {
    if (identical.has(display(q))) {
      const hint = hints.get(q.id);
      hints.set(q.id, (hint ? hint + " · " : "") + "编号 " + q.id);
    }
  }
  return hints;
}

// Disambiguate against all properties before restricting to relations.
export function relationTitles(
  schema: MetaSchema,
  titles = choiceTitles(schema.properties),
) {
  return new Map(
    schema.properties
      .filter(
        (f) => propertyControl(f.valueType) === "relation" && f.targetType,
      )
      .map((f) => [f.key, titles.get(f.key)!]),
  );
}
