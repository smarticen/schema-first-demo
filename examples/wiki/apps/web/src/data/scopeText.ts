import { propertyControl } from "@client/wiki/rules";
import type { PropertyDef } from "@client/metaschema/v1/metaschema_pb";
import type { Applicability } from "@client/wiki/v1/wiki_pb";
import { attributeValues } from "./attributeValues";
import { literalInput } from "./questionCriteria";

// A frozen catalog belongs to one source row, not to every page whose
// displayed title happens to match. Never show a missing dynamic list as all.
export function scopeText(
  field: PropertyDef,
  row: Pick<
    Applicability,
    "values" | "unknown" | "unrestricted" | "catalogs" | "contextEvidence"
  >,
) {
  const key = field.key;
  if (row.unknown.includes(key)) return "未明确";
  const all = row.unrestricted.includes(key);
  const value = row.values[key] || "";
  if (!all && !value) return "未明确";
  if (all && value) return "范围待核对";
  if (field.refRelationProp) {
    const names = attributeValues(row.catalogs[key]);
    if (!names.length || !row.contextEvidence.length) return "清单待核对";
    if (!all) return names.includes(value) ? value : "取值待核对";
    return "清单内 " + names.length + " 项均适用";
  }
  if (!all) return literalInput(field, value, {}).valid ? value : "取值待核对";
  if (propertyControl(field.valueType) === "date") return "有效日期均适用";
  if (propertyControl(field.valueType) !== "text") return "范围待核对";
  if (field.valuePolicy !== "strict") return "原文明确不限";
  const count = field.options.split("\n").filter(Boolean).length;
  return count ? "清单内 " + count + " 项均适用" : "清单待核对";
}
