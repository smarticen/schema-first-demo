import { createHash } from "node:crypto";
import { Code, ConnectError } from "@connectrpc/connect";
import type { ListTodosRequest } from "../src/gen/todo/v1/todo_pb.js";

function invalid(message: string): never {
  throw new ConnectError(message, Code.InvalidArgument);
}

// A small AIP-160 subset. Only constant SQL fragments leave this parser.
// User input is always passed separately as a bound parameter.
function predicate(input: string) {
  if (!input) return { sql: "", args: [] };
  if (input === "completed" || input === "NOT completed") {
    return { sql: " AND completed = ?", args: [Number(input === "completed")] };
  }
  const completed = /^completed\s*=\s*(true|false)$/.exec(input);
  if (completed) {
    return { sql: " AND completed = ?", args: [Number(completed[1] === "true")] };
  }
  const text = /^(title|content)\s*([=:])\s*(".*")$/u.exec(input);
  if (text?.[3]) {
    const column = text[1] === "title" ? "title" : "content";
    const sql = text[2] === "=" ? ` AND ${column} = ?` : ` AND instr(${column}, ?) > 0`;
    try {
      const value: unknown = JSON.parse(text[3]);
      if (typeof value === "string") return { sql, args: [value] };
    } catch {
      // Return the same client error for all unsupported predicates.
    }
  }
  return invalid("unsupported filter");
}

function ordering(input: string) {
  const order = /^(id|title|created_at|updated_at)(?:\s+(asc|desc))?$/.exec(input || "created_at desc");
  if (!order) return invalid("unsupported order_by");
  return `${order[1] + (order[2] === "desc" ? " DESC" : " ASC")}, rowid DESC`;
}

type Request = Omit<ListTodosRequest, "$typeName">;

export function page({ pageSize, pageToken, filter, orderBy }: Request) {
  const size = pageSize || 20;
  const signature = createHash("sha256")
    .update(JSON.stringify([filter, orderBy]))
    .digest("base64url");
  const token = (n: number) => Buffer.from(`${n}.${signature}`).toString("base64url");
  const offset = pageToken ? Number.parseInt(Buffer.from(pageToken, "base64url").toString(), 10) : 0;
  if (pageToken && (!Number.isSafeInteger(offset) || offset < 0 || token(offset) !== pageToken)) {
    return invalid("invalid page_token");
  }
  return {
    query: { ...predicate(filter.trim()), orderBy: ordering(orderBy.trim()), offset, limit: size + 1 },
    size,
    next: token(offset + size),
  };
}
