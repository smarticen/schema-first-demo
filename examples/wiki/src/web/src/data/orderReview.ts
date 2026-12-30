import { propertyControl } from "@gen/wiki/rules";
import type {
  MetaSchema,
  OrderedRange,
  OrderedBranch,
  OrderedSet,
  PropertyDef,
} from "@gen/metaschema/v1/metaschema_pb";
import { collections } from "./orderDraft";
import { rangeMembers } from "./attributeValues";

export type Scope = {
  label: string;
  owner: string;
  collection: string;
  branch: string;
  source: string;
  revision: number;
  bounds: string[];
  order: string[];
  members: Map<string, string>;
};

function endpoint(
  bound: OrderedRange["lower"],
  lower: boolean,
  branch: OrderedBranch,
) {
  if (bound?.mode === "unbounded") return lower ? "无下限" : "无上限";
  const member = branch.members.find((m) => m.id === bound?.memberId);
  if (!member) return "待核对";
  return member.label + (bound?.mode === "closed" ? "（含）" : "（不含）");
}

function source(model: MetaSchema, field: PropertyDef) {
  if (!field.ownerRelation) return "页面主题自身";
  return (
    model.properties.find((p) => p.key === field.ownerRelation)?.label ||
    "关联待核对"
  );
}
function scope(label: string, set: OrderedSet, branch: OrderedBranch): Scope {
  return {
    label,
    owner: set.ownerId,
    collection: set.label,
    branch: branch.label,
    source: "",
    revision: branch.revision,
    order: branch.members.map((m) => m.id),
    bounds: [],
    members: new Map(),
  };
}

function scopes(item: MetaSchema, types: MetaSchema[]) {
  const all = collections(item, types);
  const results = new Map<string, Scope>();
  for (const set of item.orderedSets) {
    for (const branch of set.branches) {
      const key = JSON.stringify(["order", set.ownerId, set.id, branch.id]);
      const group = scope("分支顺序", set, branch);
      for (const m of branch.members) group.members.set(m.id, m.label);
      results.set(key, group);
    }
  }
  for (const field of item.properties) {
    if (propertyControl(field.valueType) === "ordered_set") {
      const names = new Set(
        all.filter((set) => set.id === field.orderedSetId).map((s) => s.label),
      );
      const key = JSON.stringify([
        "field",
        field.key,
        field.orderedSetId,
        field.ownerRelation,
      ]);
      results.set(key, {
        label: field.label,
        owner: "",
        collection: [...names].join(" / "),
        branch: "",
        order: [],
        revision: 0,
        members: new Map(),
        bounds: [],
        source: source(item, field),
      });
    }
    for (const r of field.ranges) {
      const set = all.find((s) => s.ownerId === r.ownerId && s.id === r.setId);
      const branch = set?.branches.find(
        (b) => b.id === r.branchId && b.revision === r.revision,
      );
      if (!set || !branch) continue;
      const key = JSON.stringify([
        "range",
        field.key,
        r.ownerId,
        r.setId,
        r.branchId,
      ]);
      const group = results.get(key) ?? scope(field.label, set, branch);
      group.source = source(item, field);
      group.bounds.push(
        endpoint(r.lower, true, branch) +
          " 至 " +
          endpoint(r.upper, false, branch),
      );
      for (const m of rangeMembers(set, r)) group.members.set(m.id, m.label);
      results.set(key, group);
    }
  }
  return results;
}

type ReviewGroup = {
  key: string;
  from?: string;
  a?: Scope;
  b?: Scope;
  group: Scope;
};

export function reviewGroups(
  live: MetaSchema | undefined,
  current: MetaSchema,
  published: MetaSchema[],
  types: MetaSchema[],
  incoming: MetaSchema[] = [],
): ReviewGroup[] {
  const before = live ? scopes(live, published) : new Map<string, Scope>();
  const next = scopes(current, types);
  const groups: ReviewGroup[] = [];
  const moved = new Set<string>();
  // A moved scope needs a side-by-side comparison even when its destination
  // is new, its revision is unchanged, or it disappears in the proposed merge.
  for (const source of incoming) {
    for (const [path, a] of scopes(source, published)) {
      const b = next.get(path);
      moved.add(path);
      groups.push({
        key: JSON.stringify(["merge", source.id, path]),
        from: source.title,
        a,
        b,
        group: b ?? a,
      });
    }
  }
  for (const key of new Set([...before.keys(), ...next.keys()])) {
    const a = before.get(key),
      b = next.get(key);
    if (!a && moved.has(key)) continue;
    if (a && b && !a.bounds.length && a.revision === b.revision) continue;
    groups.push({ key, a, b, group: (b ?? a)! });
  }
  return groups;
}
