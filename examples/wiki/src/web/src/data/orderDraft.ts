import { propertyControl } from "@gen/wiki/rules";
import { create } from "@bufbuild/protobuf";
import {
  OrderedBranchSchema,
  OrderedMemberSchema,
  OrderedRangeSchema,
  OrderedSetSchema,
  RangeBoundSchema,
  type OrderedSet,
  type OrderedBranch,
  type OrderedRange,
  type MetaSchema,
  type PropertyDef,
} from "@gen/metaschema/v1/metaschema_pb";

import type { PageListing } from "@gen/wiki/v1/wiki_pb";

export function orderedPage<T>(rows: T[], position: number) {
  const size = 8;
  const index = Math.max(0, Math.min(position, rows.length - 1));
  const start = Math.floor(index / size) * size;
  const end = Math.min(rows.length, start + size);
  const entries = rows
    .slice(start, end)
    .map((value, i) => ({ value, index: start + i }));
  return { entries, start, end };
}

// Large catalogs must not trigger a separate lookup of every owner.
// Resolve only the visible rows and the object chosen by the editor.
export function visibleCollections(
  sets: OrderedSet[],
  active: string[],
  requested: string,
) {
  const allowed = new Set(sets.map((s) => s.ownerId).filter(Boolean));
  const many = allowed.size > 12;
  const owner = allowed.has(requested)
    ? requested
    : active.find((s) => allowed.has(s)) || "";
  const wanted = new Set([...active, owner]);
  const visible = many ? sets.filter((s) => wanted.has(s.ownerId)) : sets;
  return { visible, allowed, owner, many };
}

type OwnerName = Pick<PageListing, "topicId" | "title" | "archived">;
type LinkTarget = OwnerName & Pick<PageListing, "schemaId" | "pageKey">;

export function matchesLink(
  page: LinkTarget | undefined,
  key: string,
  type: string,
): page is LinkTarget {
  return (
    !!page &&
    !!page.topicId &&
    !page.archived &&
    !!type &&
    page.schemaId === type &&
    !!key &&
    page.pageKey === key
  );
}

// The recent directory is only a window. Resolve just the current screen of
// linked addresses. A same-title page outside the relation is never an option.
export function linkedOwners(
  keys: string[],
  visible: string[],
  recent: readonly LinkTarget[],
  type: string,
) {
  const allowed = new Set(keys);
  const known = new Map<string, LinkTarget>();
  for (const page of recent) {
    if (allowed.has(page.pageKey) && matchesLink(page, page.pageKey, type))
      known.set(page.pageKey, page);
  }
  const missing = [...new Set(visible)].filter(
    (k) => allowed.has(k) && !known.has(k),
  );
  return { known, missing };
}

export function ownerCaption(
  page: OwnerName | undefined,
  visible: Iterable<OwnerName>,
  identify = false,
) {
  if (!page) return "对象待核对";
  if (identify && page.topicId) return page.title + " · 编号 " + page.topicId;
  for (const other of visible) {
    if (
      !other.archived &&
      other.title === page.title &&
      other.topicId &&
      other.topicId !== page.topicId
    ) {
      return page.title + " · 编号 " + page.topicId;
    }
  }
  return page.title;
}

// Two owners may have different collection IDs under the same display name.
// Prefer the owner as a hint, then use a stable ID if that is still ambiguous.
export function collectionTitles(
  sets: OrderedSet[],
  owners: ReadonlyMap<string, PageListing>,
) {
  const labels = new Map<string, Set<string>>();
  const subjects = new Map<string, Set<string>>();
  for (const set of sets) {
    if (!labels.has(set.id)) labels.set(set.id, new Set());
    labels.get(set.id)!.add(set.label);
    if (!subjects.has(set.id)) subjects.set(set.id, new Set());
    subjects.get(set.id)!.add(owners.get(set.ownerId)?.title || "对象待核对");
  }
  const titles = new Map(
    Array.from(
      labels,
      ([id, names]) => [id, [...names].join(" / ") || "未命名清单"] as const,
    ),
  );
  const repeated = () =>
    duplicateLabels([...titles.values()].map((label) => ({ label })));
  const same = repeated();
  for (const [id, label] of titles) {
    if (same.has(label))
      titles.set(id, label + " · " + [...subjects.get(id)!].join(" / "));
  }
  const ambiguous = repeated();
  for (const [id, label] of titles) {
    if (ambiguous.has(label)) titles.set(id, label + " · 编号 " + id);
  }
  return titles;
}

export function ownerType(field: PropertyDef, model: MetaSchema) {
  if (!field.ownerRelation) return model.id;
  return (
    model.properties.find(
      (p) =>
        p.key === field.ownerRelation &&
        propertyControl(p.valueType) === "relation",
    )?.targetType || ""
  );
}

export function ownerCollections(
  field: PropertyDef,
  model: MetaSchema,
  sets: OrderedSet[],
  owners: Map<string, PageListing>,
  moves?: ReadonlyMap<string, string>,
) {
  const target = ownerType(field, model);
  if (!target) return [];
  return sets.filter((set) => {
    const page = owners.get(set.ownerId);
    return (
      !!page &&
      !page.archived &&
      (moves?.get(page.schemaId) || page.schemaId) === target
    );
  });
}

export const freshKey = () => "k_" + crypto.randomUUID().replaceAll("-", "");

export function duplicateLabels(items: { label: string }[]) {
  const used = new Set<string>(),
    repeated = new Set<string>();
  for (const { label } of items) {
    const name = label.trim();
    if (!name) continue;
    if (used.has(name)) repeated.add(name);
    used.add(name);
  }
  return repeated;
}

export function draftMember() {
  return create(OrderedMemberSchema, { id: freshKey() });
}
export function draftBranch(label = "") {
  return create(OrderedBranchSchema, {
    id: freshKey(),
    label,
    revision: 1,
    members: [draftMember()],
  });
}
export function draftSet(shared?: OrderedSet) {
  return create(OrderedSetSchema, {
    id: shared?.id || freshKey(),
    label: shared?.label || "",
    branches: [draftBranch("主线")],
  });
}
export function revise(
  branch: OrderedBranch,
  live?: OrderedBranch,
): OrderedBranch {
  if (!live) return { ...branch, revision: 1 };
  const unchanged =
    branch.members.length === live.members.length &&
    branch.members.every((member, i) => live.members[i]?.id === member.id);
  return { ...branch, revision: live.revision + (unchanged ? 0 : 1) };
}

export function collections(current: MetaSchema, types: MetaSchema[]) {
  return [current, ...types.filter((t) => t.id !== current.id)].flatMap(
    (t) => t.orderedSets,
  );
}
export function bound(range: OrderedRange, mode: string, memberId: string) {
  if (mode === "unbounded") return create(RangeBoundSchema, { mode });
  return create(RangeBoundSchema, {
    mode,
    memberId,
    ownerId: range.ownerId,
    setId: range.setId,
    branchId: range.branchId,
    revision: range.revision,
  });
}
export function draftRange(set: OrderedSet, b: OrderedBranch) {
  const r = create(OrderedRangeSchema, {
    ownerId: set.ownerId,
    setId: set.id,
    branchId: b.id,
    revision: b.revision,
  });
  r.lower = bound(r, "closed", b.members[0]?.id || "");
  r.upper = bound(r, "closed", b.members.at(-1)?.id || "");
  return r;
}
// Keep the same member identities when reviewing a reordered branch. A
// removed endpoint stays visibly unbound until the editor selects another.
export function revisit(r: OrderedRange, b: OrderedBranch) {
  const next = { ...r, revision: b.revision };
  const update = (endpoint: OrderedRange["lower"]) =>
    endpoint
      ? bound(
          next,
          endpoint.mode,
          b.members.some((m) => m.id === endpoint.memberId)
            ? endpoint.memberId
            : "",
        )
      : undefined;
  return { ...next, lower: update(r.lower), upper: update(r.upper) };
}
export function reorder<T>(rows: T[], index: number, delta?: number) {
  const list = rows.slice();
  const moved = list.splice(index, 1);
  if (delta !== undefined) list.splice(index + delta, 0, ...moved);
  return list;
}
export function updateAt<T>(rows: T[], index: number, item: T) {
  return rows.map((row, i) => (i === index ? item : row));
}
