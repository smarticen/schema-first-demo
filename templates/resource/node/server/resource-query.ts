import { createHash, randomUUID } from "node:crypto";
import { fromJson } from "@bufbuild/protobuf";
import { timestampNow } from "@bufbuild/protobuf/wkt";
import type { ResourceField } from "../src/gen/resource.js";
import { type Dialect, encode, identifier, invalid, type Table, timestamp, type Value } from "./record.js";

export interface ListRequest {
  pageSize: number;
  pageToken: string;
  orderBy: string;
  filter: string;
}

function literalValue(table: Table, kind: ResourceField["kind"], text: string) {
  if (kind === "bool") {
    if (text !== "true" && text !== "false") return invalid(table, "expected a boolean");
    return text === "true";
  }
  if (kind === "string" || kind === "timestamp") {
    const value: unknown = JSON.parse(text);
    if (typeof value !== "string") return invalid(table, "expected a quoted string");
    return value;
  }
  // Protobuf-ES parses numeric strings without losing 64-bit integer precision.
  return text;
}

// Expand only a bounded disjunction of literal IDs. Other fields still
// support a single typed equality or string containment predicate.
function byIDs(table: Table, input: string) {
  const terms = input.split(/\s+OR\s+/u, 101);
  if (terms.length > 100) return invalid(table, "too many IDs");
  const args = terms.map((term) => {
    const match = /^id\s*=\s*"([a-fA-F0-9-]{36})"$/u.exec(term);
    if (!match?.[1]) return invalid(table, "invalid ID filter");
    return match[1];
  });
  return { where: ` AND id IN (${args.map(() => "?").join(", ")})`, args };
}

function predicate(table: Table, input: string, dialect: Dialect) {
  if (!input) return { where: "", args: [] };
  if (/^id\s*=/u.test(input)) return byIDs(table, input);
  const match = /^([a-z][a-z0-9_]*)\s*([=:])(.+)$/u.exec(input);
  const field = table.byName.get(match?.[1] ?? "");
  const literal = match?.[3]?.trimStart();
  const contains = match?.[2] === ":";
  if (!field?.filterable || !literal || (contains && field.kind !== "string")) {
    return invalid(table, "unsupported filter");
  }
  const column = identifier(field.column, dialect);
  const position = dialect === "postgres" ? "strpos" : "instr";
  try {
    const item = fromJson(table.resource.schema, { [field.name]: literalValue(table, field.kind, literal) });
    return {
      where: contains ? ` AND ${position}(${column}, ?) > 0` : ` AND ${column} = ?`,
      args: [encode(table, item, field)],
    };
  } catch {
    return invalid(table, `invalid filter for ${field.name}`);
  }
}

function ordering(table: Table, input: string, dialect: Dialect) {
  const match = /^([a-z][a-z0-9_]*)(?:\s+(asc|desc))?$/u.exec(input || "id");
  const name = match?.[1];
  const field = table.byName.get(name ?? "");
  if (!name || (field ? !field.sortable : !["id", "created_at", "updated_at"].includes(name))) {
    return invalid(table, "unsupported order_by");
  }
  const column = identifier(field?.column ?? name, dialect);
  const direction = match?.[2] === "desc" ? "DESC" : "ASC";
  const unsigned = field?.kind === "uint64" ? `(${column} < 0) ${direction}, ` : "";
  return `${unsigned}${column} ${direction}${name === "id" ? "" : ", id ASC"}`;
}

export function page(table: Table, { pageSize, pageToken, filter, orderBy }: ListRequest, dialect: Dialect) {
  const size = pageSize || 20;
  if (!Number.isInteger(size) || size < 1 || size > 100) return invalid(table, "invalid page_size");
  const key = createHash("sha256")
    .update(JSON.stringify([table.resource.table, filter, orderBy]))
    .digest("base64url");
  const token = (n: number) => Buffer.from(`${n}.${key}`).toString("base64url");
  if (pageToken.length > 128) return invalid(table, "invalid page_token");
  const offset = pageToken ? Number.parseInt(Buffer.from(pageToken, "base64url").toString(), 10) : 0;
  if (pageToken && (!Number.isSafeInteger(offset + size) || offset < 0 || token(offset) !== pageToken)) {
    return invalid(table, "invalid page_token");
  }
  return {
    query: {
      ...predicate(table, filter.trim(), dialect),
      order: ordering(table, orderBy.trim(), dialect),
      limit: size + 1,
      offset,
    },
    size,
    next: token(offset + size),
  };
}

export type Action =
  | { kind: "get" | "delete"; id: string }
  | { kind: "create"; values: Value[] }
  | { kind: "update"; id: string; values: (Value | null)[] }
  | { kind: "list"; query: ReturnType<typeof page>["query"] };

// All request values are bound parameters. Only schema names and checked list
// operators appear in SQL. MySQL reads a write back on the same transaction.
export function statement(binding: Table, action: Action, dialect: Dialect) {
  const quote = (name: string) => identifier(name, dialect);
  const table = quote(binding.resource.table);
  const returning = dialect === "mysql" ? "" : " RETURNING *";
  const active = ` WHERE id = ? AND status = 1${returning}`;
  switch (action.kind) {
    case "list": {
      const { where, args, order, limit, offset } = action.query;
      return {
        sql: `SELECT * FROM ${table} WHERE status = 1${where} ORDER BY ${order} LIMIT ? OFFSET ?`,
        args: [...args, limit, offset],
      };
    }
    case "get":
      return { sql: `SELECT * FROM ${table} WHERE id = ? AND status = 1`, args: [action.id] };
    case "create": {
      const columns = [
        "id",
        "created_at",
        "updated_at",
        ...binding.columns.filter((f) => !f.outputOnly).map((f) => f.column),
      ];
      const id = randomUUID();
      const now = timestamp(binding, timestampNow());
      return {
        id,
        sql: `INSERT INTO ${table} (${columns.map(quote).join(", ")}) VALUES (${columns.map(() => "?").join(", ")})${returning}`,
        args: [id, now, now, ...action.values],
      };
    }
    case "update": {
      // Null marks an omitted mask path, distinct from every protobuf default.
      const assignments = binding.columns
        .filter((_, i) => action.values[i] !== null)
        .map((field) => `${quote(field.column)} = ?`);
      assignments.push("updated_at = ?");
      return {
        id: action.id,
        sql: `UPDATE ${table} SET ${assignments.join(", ")}${active}`,
        args: [...action.values.filter((v) => v !== null), timestamp(binding, timestampNow()), action.id],
      };
    }
    case "delete":
      return {
        id: action.id,
        sql: `UPDATE ${table} SET status = 2, updated_at = ?${active}`,
        args: [timestamp(binding, timestampNow()), action.id],
      };
  }
}
