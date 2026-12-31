import { propertyControl, literalProperty } from "@client/wiki/rules";
import type { PropertyDef } from "@client/metaschema/v1/metaschema_pb";
import { attributeValues } from "./attributeValues";

function validDate(value: string) {
  if (!/^\d{4}-\d\d-\d\d$/.test(value) || value.startsWith("0000"))
    return false;
  const day = new Date(value + "T00:00:00Z");
  return (
    !Number.isNaN(day.getTime()) && day.toISOString().slice(0, 10) === value
  );
}

// Validate both search keys and original declarations using the same
// published field. Never split labels by punctuation or infer number order.
export function literalInput(
  field: PropertyDef | undefined,
  value: string,
  owner: Record<string, string>,
) {
  const ref = field?.refRelationProp.split(".")[1];
  const raw = ref && Object.hasOwn(owner, ref) ? owner[ref] : undefined;
  const choices = field?.refRelationProp
    ? attributeValues(raw)
    : (field?.options || "").split("\n").filter(Boolean);
  const options = [...new Set(choices)];
  const constrained =
    !!field?.refRelationProp || field?.valuePolicy === "strict";
  let error = "";
  if (!field || !literalProperty(field.valueType)) {
    error = "这个条件已失效，请重新选择问题。";
  } else if (propertyControl(field.valueType) === "date") {
    if (value && !validDate(value)) error = "请填写有效的年、月、日。";
  } else if (constrained && !options.length) {
    error = field.refRelationProp
      ? "当前对象还没有可用的取值。"
      : "这个条件还没有可用的取值。";
  } else if (constrained && value && !options.includes(value)) {
    error = "请从清单中选择，保留原文的大小写和标点。";
  }
  return { options, error, valid: !error && !!value.trim() };
}
