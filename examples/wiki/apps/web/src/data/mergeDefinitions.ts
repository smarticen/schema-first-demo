import { orderedProperty } from "@client/wiki/rules";
import type {
  MetaSchema,
  PropertyDef,
  SchemaChange,
} from "@client/metaschema/v1/metaschema_pb";

export type Moves = ReadonlyMap<string, string>;

export function pendingMerges(pending: SchemaChange[]): Moves {
  return new Map(
    pending
      .filter((c) => c.strategy === "merge" && c.targetId)
      .map((c) => [c.schemaId, c.targetId]),
  );
}

function dependencies(source: MetaSchema) {
  const keys = new Set<string>();
  for (const q of source.questions) {
    for (const id of [q.ownerRelation, q.primaryField, ...q.axisIds])
      if (id) keys.add(id);
  }
  const byKey = new Map(source.properties.map((f) => [f.key, f]));
  for (const f of source.properties)
    if (orderedProperty(f.valueType)) keys.add(f.key);
  for (const key of keys) {
    const f = byKey.get(key);
    const owner = f?.ownerRelation || f?.refRelationProp.split(".")[0];
    if (owner) keys.add(owner);
  }
  return source.properties.filter((f) => keys.has(f.key));
}

function samePath(a: PropertyDef, b: PropertyDef) {
  return (
    a.valueType === b.valueType &&
    a.ownerRelation === b.ownerRelation &&
    a.targetType === b.targetType &&
    a.orderedSetId === b.orderedSetId &&
    a.refRelationProp === b.refRelationProp
  );
}

function path(r: PropertyDef["ranges"][number]) {
  return JSON.stringify([r.ownerId, r.setId, r.branchId]);
}

// Keep the destination's own edits. Never borrow a similarly named field
// or regenerate a question, set, branch or member identity during a merge.
export function carryDefinitions(source: MetaSchema, target: MetaSchema) {
  const id = (s: MetaSchema["orderedSets"][number]) =>
    JSON.stringify([s.ownerId, s.id]);
  const assigned = new Set(target.orderedSets.map(id));
  const sets = source.orderedSets.filter((s) => !assigned.has(id(s)));
  const known = new Set(target.questions.map((q) => q.id));
  const questions = source.questions.filter((q) => !known.has(q.id));
  const fields = new Map(target.properties.map((f) => [f.key, f]));
  const conflicts: string[] = [];
  let changed = !!(sets.length || questions.length);
  for (const old of dependencies(source)) {
    const field = fields.get(old.key);
    if (!field) {
      fields.set(old.key, old);
      changed = true;
      continue;
    }
    if (!samePath(old, field)) {
      conflicts.push(old.label || old.key);
      continue;
    }
    const present = new Set(field.ranges.map(path));
    const missing = old.ranges.filter((r) => !present.has(path(r)));
    if (missing.length) {
      fields.set(field.key, {
        ...field,
        ranges: [...field.ranges, ...missing],
      });
      changed = true;
    }
  }
  const patch =
    changed && !conflicts.length
      ? {
          properties: [...fields.values()],
          orderedSets: [...target.orderedSets, ...sets],
          questions: [...target.questions, ...questions],
        }
      : undefined;
  return { patch, conflicts, sets: sets.length, questions: questions.length };
}
