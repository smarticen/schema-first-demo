import { propertyControl } from "@client/wiki/rules";
import type {
  MetaSchema,
  OrderedSet,
  PropertyDef,
} from "@client/metaschema/v1/metaschema_pb";

// Scalar source labels are exact. JSON arrays are the compatibility
// representation for repeated values in the generated string-map contract.
export type StoredPoint = {
  kind: "member";
  set_id: string;
  branch_id: string;
  revision: number;
  member_id: string;
};
export type AttributeRow = {
  owner?: string;
  point?: StoredPoint;
  value: string;
};

export function attributeRows(raw?: string): AttributeRow[] {
  if (!raw || typeof raw !== "string") return [];
  if (!raw.startsWith("[")) return [{ value: raw }];
  try {
    const values: unknown = JSON.parse(raw);
    if (Array.isArray(values)) {
      const result: AttributeRow[] = [];
      for (const row of values) {
        if (typeof row === "string") result.push({ value: row });
        else if (row && typeof row.value === "string")
          result.push(row as AttributeRow);
        else return [];
      }
      return result;
    }
  } catch {
    // An old value with a literal opening bracket is a scalar.
  }
  return [{ value: raw }];
}
export function attributeValues(raw?: string): string[] {
  return attributeRows(raw).map((row) => row.value);
}
export function displayValues(raw?: string): string {
  return attributeValues(raw).join("、");
}
export function packValues(rows: AttributeRow[]): string {
  if (!rows.length) return "";
  if (rows.some((row) => row.owner || row.point)) return JSON.stringify(rows);
  const values = rows.map((r) => r.value);
  if (values.length === 1 && !values[0]!.startsWith("[")) return values[0]!;
  return JSON.stringify(values);
}
export function parseAttributes(source: string): Record<string, string> {
  const data: unknown = JSON.parse(source);
  if (!data || typeof data !== "object" || Array.isArray(data))
    throw new Error("无法读取原稿属性");
  return Object.fromEntries(
    Object.entries(data).map(([key, value]) => {
      if (typeof value === "string") return [key, packValues([{ value }])];
      if (Array.isArray(value)) return [key, JSON.stringify(value)];
      throw new Error("无法读取原稿属性");
    }),
  );
}

export function selectedPoint(row: AttributeRow) {
  const p = row.point;
  return JSON.stringify({
    owner: row.owner,
    point: p && {
      kind: p.kind,
      set_id: p.set_id,
      branch_id: p.branch_id,
      revision: p.revision,
      member_id: p.member_id,
    },
  });
}
type Branch = OrderedSet["branches"][number];

export function eligibleMembers(
  field: PropertyDef | undefined,
  set: OrderedSet | undefined,
  branch: Branch | undefined,
) {
  if (
    !field ||
    !set ||
    !branch ||
    !set.ownerId ||
    field.orderedSetId !== set.id
  )
    return [];
  const registered = set.branches.find(
    (b) => b.id === branch.id && b.revision === branch.revision,
  );
  if (!registered) return [];
  if (propertyControl(field.valueType) === "ordered_set")
    return registered.members;
  if (propertyControl(field.valueType) !== "range") return [];
  const eligible = new Set(
    field.ranges
      .filter((r) => r.branchId === branch.id)
      .flatMap((r) => rangeMembers(set, r)),
  );
  return registered.members.filter((member) => eligible.has(member));
}

// Test the complete interval. Its first member alone cannot establish
// membership, and endpoints outside the field can still be valid open bounds.
export function permittedRange(
  field: PropertyDef | undefined,
  set: OrderedSet | undefined,
  branch: Branch | undefined,
  range: Range | undefined,
) {
  if (
    !range ||
    !branch ||
    range.branchId !== branch.id ||
    range.revision !== branch.revision
  )
    return false;
  const members = rangeMembers(set, range);
  const allowed = new Set(eligibleMembers(field, set, branch));
  return members.length > 0 && members.every((member) => allowed.has(member));
}

export function pointOptions(
  field: PropertyDef,
  types: MetaSchema[],
  owner?: string,
) {
  const result: { row: AttributeRow; label: string; key: string }[] = [];
  for (const set of types.flatMap((t) => t.orderedSets)) {
    if (
      set.id !== field.orderedSetId ||
      (owner !== undefined && owner !== set.ownerId)
    )
      continue;
    for (const branch of set.branches) {
      for (const member of eligibleMembers(field, set, branch)) {
        const row: AttributeRow = {
          owner: set.ownerId,
          value: member.label,
          point: {
            kind: "member",
            set_id: set.id,
            branch_id: branch.id,
            revision: branch.revision,
            member_id: member.id,
          },
        };
        result.push({
          row,
          label: branch.label + " · " + member.label,
          key: selectedPoint(row),
        });
      }
    }
  }
  return result;
}

type Range = PropertyDef["ranges"][number];
export function rangeMembers(set: OrderedSet | undefined, r: Range) {
  if (!set || r.setId !== set.id || r.ownerId !== set.ownerId) return [];
  const b = set.branches.find(
    (b) => b.id === r.branchId && b.revision === r.revision,
  );
  if (!b) return [];
  function endpoint(bound: Range["lower"], lower: boolean) {
    if (!bound || !b) return -1;
    if (bound.mode === "unbounded") {
      if (
        bound.ownerId ||
        bound.setId ||
        bound.branchId ||
        bound.revision ||
        bound.memberId
      )
        return -1;
      return lower ? 0 : b.members.length;
    }
    if (
      (bound.mode !== "open" && bound.mode !== "closed") ||
      bound.setId !== r.setId ||
      bound.ownerId !== r.ownerId ||
      bound.branchId !== r.branchId ||
      bound.revision !== r.revision
    )
      return -1;
    const i = b.members.findIndex((m) => m.id === bound.memberId);
    return i < 0 ? -1 : i + (lower === (bound.mode === "open") ? 1 : 0);
  }
  const start = endpoint(r.lower, true),
    end = endpoint(r.upper, false);
  return start < 0 || end <= start ? [] : b.members.slice(start, end);
}

// Check only the selected segment of the local draft. An out-of-range
// member does not imply a negative answer to any business question.
export function membership(
  set: OrderedSet,
  range: Range,
  path: string,
  member: string,
) {
  const branch = set.branches.find((b) => b.id === path);
  const covered = rangeMembers(set, range);
  if (!branch?.members.some((m) => m.id === member) || !covered.length)
    return "unknown";
  if (path !== range.branchId) return "incomparable";
  return covered.some((m) => m.id === member) ? "inside" : "outside";
}
