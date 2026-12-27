import { create, isMessage, type Message } from "@bufbuild/protobuf";
import { isReflectMessage, reflect } from "@bufbuild/protobuf/reflect";
import { TimestampSchema, timestampDate, timestampFromDate } from "@bufbuild/protobuf/wkt";
import { type ResourceDefinition, type ResourceRecord, resources } from "./gen/resource.js";

function describe(resource: ResourceDefinition) {
  const fields = resource.fields.map((field) => {
    const descriptor = resource.schema.fields.find((candidate) => candidate.name === field.name);
    if (!descriptor) throw new Error(`Unknown field ${resource.name}.${field.name}`);
    return { ...field, descriptor };
  });
  const scalar = fields.filter((field) => !field.reference);
  const primary =
    scalar.find((field) => field.name === resource.displayField) ??
    scalar.find((field) => field.kind === "string" && /^(name|title|label)$/.test(field.name)) ??
    scalar.find((field) => field.kind === "string") ??
    scalar[0];
  const columns = [
    ...fields.filter((field) => field.reference),
    ...scalar.filter((field) => field !== primary),
  ].slice(0, 4);
  const editable = fields.some((field) => !field.outputOnly && !field.immutable);
  return { ...resource, fields, primary, columns, editable };
}

export const models = resources.map(describe);
export type Model = (typeof models)[number];
export type Field = Model["fields"][number];
if (!models[0]) throw new Error("No resource registered");
export const first = models[0];
export const fields = first.fields;

export function referenced(field: Field) {
  const target = models.find((model) => model.name === field.reference?.name);
  if (!target) throw new Error(`Missing resource for ${field.name}`);
  return target;
}

export function childrenOf(parent: Model) {
  return models.flatMap((model) =>
    model.fields
      .filter((field) => field.reference?.name === parent.name && field.filterable)
      .map((field) => ({ model, field })),
  );
}

export const recordId = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i;

export const dateFormat = new Intl.DateTimeFormat("zh-CN", {
  dateStyle: "medium",
  timeStyle: "medium",
});

// datetime-local expects wall time and strips insignificant seconds and fractions.
function localTime(date: Date) {
  const local = new Date(date.getTime() - date.getTimezoneOffset() * 60_000).toISOString();
  if (date.getMilliseconds()) return local.slice(0, -1).replace(/0+$/, "");
  return local.slice(0, date.getSeconds() ? 19 : 16);
}

export function textFor(record: Message, field: Field, editing = false) {
  const view = reflect(field.descriptor.parent, record);
  const value = view.get(field.descriptor);
  if (isReflectMessage(value) && isMessage(value.message, TimestampSchema)) {
    if (!view.isSet(field.descriptor)) return "";
    const instant = timestampDate(value.message);
    return editing ? localTime(instant) : dateFormat.format(instant);
  }
  if (!editing && typeof value === "boolean") return value ? "是" : "否";
  return String(value);
}

export function nameFor(record: Message, model: Model) {
  return (model.primary && textFor(record, model.primary).trim()) || "未命名";
}

export class InvalidField extends Error {
  constructor(readonly field: Field) {
    super(
      field.reference
        ? `请选择${field.label}。`
        : field.kind === "timestamp"
          ? "请选择有效的本地日期和时间。"
          : `请输入有效的 ${field.kind} 数值。`,
    );
  }
}

function parse(field: Field, text: string) {
  switch (field.kind) {
    case "string":
      return text;
    case "bool":
      return text === "true";
    case "timestamp": {
      const date = new Date(text);
      // Reject nonexistent local times instead of silently shifting across a DST gap.
      const wallTime = date.getTime() - date.getTimezoneOffset() * 60_000;
      if (wallTime !== Date.parse(`${text}Z`) || date.getUTCFullYear() < 1 || date.getUTCFullYear() > 9999) {
        throw new InvalidField(field);
      }
      return reflect(TimestampSchema, timestampFromDate(date));
    }
    case "int64":
    case "uint64":
      if (!/^-?\d+$/.test(text)) throw new InvalidField(field);
      return BigInt(text);
    default: {
      const value = field.kind === "float" ? Math.fround(Number(text)) : Number(text);
      if (text.trim() === "" || !Number.isFinite(value)) throw new InvalidField(field);
      return value;
    }
  }
}

// Protobuf-ES checks the exact scalar range. Mask paths use proto names even
// for zero, false or a cleared timestamp whose value is absent on the wire.
export function readForm(data: FormData, original?: ResourceRecord, model: Model = first) {
  const value = create(model.schema, { id: original?.id ?? "" });
  const draft = reflect(model.schema, value);
  const paths: string[] = [];
  for (const field of model.fields) {
    if (field.outputOnly || (original && field.immutable)) continue;
    const raw = field.kind === "bool" ? String(data.has(field.name)) : String(data.get(field.name) ?? "");
    if (field.reference && (raw || field.required) && !recordId.test(raw)) throw new InvalidField(field);
    const before = original && textFor(original, field, true);
    if (raw === before) continue;
    if (field.kind !== "timestamp" || raw) {
      try {
        draft.set(field.descriptor, parse(field, raw));
      } catch {
        throw new InvalidField(field);
      }
    }
    if (textFor(value, field, true) === before) draft.clear(field.descriptor);
    else paths.push(field.name);
  }
  return { value, paths };
}
