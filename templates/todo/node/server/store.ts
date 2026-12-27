import { randomUUID } from "node:crypto";
import { DatabaseSync, type SQLOutputValue, type StatementSync } from "node:sqlite";
import { create } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { workerData } from "piscina";
import { type Todo, TodoSchema } from "../src/gen/todo/v1/todo_pb.js";
import type { page } from "./query.js";

type Fields = Pick<Todo, "title" | "content" | "completed">;

export type Action =
  | { kind: "open" | "close" }
  | { kind: "get" | "delete"; id: string }
  | { kind: "create"; fields: Fields }
  | { kind: "update"; id: string; fields: Partial<Fields> }
  | { kind: "list"; query: ReturnType<typeof page>["query"] };

export type Job = { action: Action; deadline?: number };

// A single worker owns the SQLite handle. DatabaseSync never blocks the HTTP
// event loop. Use an async client pool for a multi-instance deployment.
function connect() {
  const db = new DatabaseSync(workerData.database);
  db.exec("PRAGMA busy_timeout = 2000; PRAGMA journal_mode = WAL");
  db.exec(
    "CREATE TABLE IF NOT EXISTS todos (" +
      "id TEXT PRIMARY KEY, title TEXT NOT NULL, content TEXT NOT NULL, " +
      "completed INTEGER NOT NULL, status INTEGER NOT NULL, " +
      "created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL) STRICT;" +
      "CREATE INDEX IF NOT EXISTS todos_created ON todos(status, created_at);" +
      "CREATE INDEX IF NOT EXISTS todos_completed ON todos(status, completed, created_at);",
  );
  return {
    db,
    lists: new Map<string, StatementSync>(),
    get: db.prepare("SELECT * FROM todos WHERE id = ? AND status = 1"),
    create: db.prepare(
      "INSERT INTO todos(id, title, content, completed, status, created_at, updated_at) " +
        "VALUES (?, ?, ?, ?, 1, ?, ?) RETURNING *",
    ),
    update: db.prepare(
      "UPDATE todos SET title = coalesce(?, title), content = coalesce(?, content), " +
        "completed = coalesce(?, completed), updated_at = ? WHERE id = ? AND status = 1 RETURNING *",
    ),
    remove: db.prepare("UPDATE todos SET status = 2, updated_at = ? WHERE id = ? AND status = 1 RETURNING *"),
  };
}

function todo(row: Record<string, SQLOutputValue>) {
  return create(TodoSchema, {
    id: String(row.id),
    title: String(row.title),
    content: String(row.content),
    completed: Boolean(row.completed),
    status: Number(row.status),
    createdAt: timestampFromMs(Number(row.created_at)),
    updatedAt: timestampFromMs(Number(row.updated_at)),
  });
}

let store: ReturnType<typeof connect> | undefined;

export default function execute({ action, deadline }: Job): Todo[] | null {
  const now = Date.now();
  if (deadline !== undefined && now >= deadline) return null;
  store ??= connect();
  const sql = store;
  let row: Record<string, SQLOutputValue> | undefined;
  switch (action.kind) {
    case "open":
      return [];
    case "close":
      sql.db.close();
      store = undefined;
      return [];
    case "list": {
      const q = action.query;
      const query = `SELECT * FROM todos WHERE status = 1${q.sql} ORDER BY ${q.orderBy} LIMIT ? OFFSET ?`;
      // The parser emits only finite combinations of literal SQL fragments.
      let statement = sql.lists.get(query);
      if (!statement) {
        statement = sql.db.prepare(query);
        sql.lists.set(query, statement);
      }
      return statement.all(...q.args, q.limit, q.offset).map(todo);
    }
    case "get":
      row = sql.get.get(action.id);
      break;
    case "create": {
      const { title, content, completed } = action.fields;
      row = sql.create.get(randomUUID(), title, content, Number(completed), now, now);
      break;
    }
    case "update": {
      const { title, content, completed } = action.fields;
      row = sql.update.get(
        title ?? null,
        content ?? null,
        completed === undefined ? null : Number(completed),
        now,
        action.id,
      );
      break;
    }
    case "delete":
      row = sql.remove.get(now, action.id);
      break;
  }
  return row ? [todo(row)] : [];
}
