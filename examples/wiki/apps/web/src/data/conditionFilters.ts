import { propertyControl } from "@client/wiki/rules";
import type { MetaSchema } from "@client/metaschema/v1/metaschema_pb";

// Empty controls are omitted. Non-empty conditions keep the exact original spelling.
export function classifyFilters(
  schema: MetaSchema | undefined,
  values: Record<string, string>,
) {
  const conditions: Record<string, string> = {},
    filters: Record<string, string> = {};
  let subject = "";
  for (const p of schema?.properties || []) {
    const value = values[p.key];
    if (!value) continue;
    if (!p.applicability) filters[p.key] = value;
    else if (propertyControl(p.valueType) === "relation") subject = value;
    else conditions[p.key] = value;
  }
  return { subject, conditions, filters };
}
