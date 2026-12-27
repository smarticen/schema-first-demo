import { create, fromJson, isMessage, type Message, toJson } from "@bufbuild/protobuf";
import { type Timestamp, TimestampSchema } from "@bufbuild/protobuf/wkt";
import { Code } from "@connectrpc/connect";
import { type ResourceField, type ResourceRecord, resources } from "../src/gen/resource.js";
import { serviceError } from "../src/gen/sdk.js";
import { tables as schema } from "./gen/resource_sql.js";

export type Value = string | bigint | number;
export type Dialect = "sqlite" | "postgres" | "mysql";
export const tables = resources.map((resource) => {
  const sql = schema.get(resource.table);
  if (!sql) throw new Error(`Missing SQL binding for ${resource.table}`);
  const columns = resource.fields.map((field) => {
    const mapping = sql.storage.get(field.name);
    if (!mapping) throw new Error(`Missing SQL mapping for ${resource.table}.${field.name}`);
    return { ...field, ...mapping };
  });
  return { resource, sql, columns, byName: new Map(columns.map((field) => [field.name, field])) };
});
export type Table = (typeof tables)[number];

export function invalid({ resource }: Table, message: string): never {
  const fault = serviceError(
    resource.service.typeName,
    `${resource.name.toUpperCase()}_INVALID_ARGUMENT`,
    `invalid ${resource.name} argument`,
    Code.InvalidArgument,
  );
  fault.cause = new Error(message);
  throw fault;
}

// Only names from the generated schema become identifiers, never request values.
export function identifier(name: string, dialect: Dialect) {
  if (dialect === "mysql") return `\`${name.replaceAll("`", "``")}\``;
  return `"${name.replaceAll('"', '""')}"`;
}

// Keep all nine fractional digits so UTC timestamps sort chronologically.
export function timestamp(table: Table, value: Timestamp) {
  if (value.nanos < 0 || value.nanos >= 1_000_000_000) return invalid(table, "invalid timestamp");
  try {
    const text = toJson(TimestampSchema, value);
    return `${text.slice(0, 19)}.${String(value.nanos).padStart(9, "0")}Z`;
  } catch {
    return invalid(table, "invalid timestamp");
  }
}

export function encode(table: Table, item: Message, field: ResourceField): Value {
  const value: unknown = Reflect.get(item, field.localName);
  if (field.kind === "timestamp") {
    if (value === undefined) return "";
    if (isMessage(value, TimestampSchema)) return timestamp(table, value);
  }
  if (typeof value === "string") return value;
  if (typeof value === "boolean") return Number(value);
  if (typeof value === "number" && Number.isFinite(value)) return value;
  // All three dialects store signed 64-bit integers. Match Go's int64(uint64).
  if (typeof value === "bigint") return BigInt.asIntN(64, value);
  return invalid(table, `invalid ${field.name}`);
}

export function decode({ resource, columns }: Table, row: Record<string, unknown>): ResourceRecord {
  const item = Object.assign(create(resource.schema), {
    id: String(row.id),
    status: Number(row.status),
    createdAt: fromJson(TimestampSchema, String(row.created_at)),
    updatedAt: fromJson(TimestampSchema, String(row.updated_at)),
  });
  for (const field of columns) {
    const value = row[field.column];
    if (value == null) throw new Error(`missing column ${field.column}`);
    let decoded: unknown;
    switch (field.kind) {
      case "timestamp":
        decoded = value === "" ? undefined : fromJson(TimestampSchema, String(value));
        break;
      case "string":
        decoded = String(value);
        break;
      case "bool":
        decoded = value === true || value === 1 || value === 1n || value === "1";
        break;
      case "int64":
      case "uint64": {
        // Both network drivers return BIGINT as text. Never accept a lossy JS number.
        const integer = typeof value === "string" ? BigInt(value) : value;
        if (typeof integer !== "bigint") throw new Error(`invalid integer in ${field.name}`);
        decoded = field.kind === "int64" ? integer : BigInt.asUintN(64, integer);
        break;
      }
      default:
        decoded = Number(value);
    }
    Reflect.set(item, field.localName, decoded);
  }
  return item;
}
