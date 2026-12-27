import { DatabaseSync, type StatementSync } from "node:sqlite";
import { LRUCache } from "lru-cache";
import { workerData } from "piscina";
import type { ResourceRecord } from "../src/gen/resource.js";
import { decode, tables } from "./record.js";
import { type Action, statement } from "./resource-query.js";
import { initialize } from "./schema.js";

export type Job =
  | { kind: "open" | "close" }
  | { kind: "query"; resource: string; action: Action; deadline?: number; canceled: Int32Array };
export type Result =
  ResourceRecord[] | "missing" | "referenced" | "duplicate" | "expired" | "canceled" | "busy" | "constraint";

const bindings = new Map(tables.map((binding) => [binding.resource.name, binding]));

// One worker owns the connection and a bounded set of prepared statements.
function connect() {
  const db = new DatabaseSync(workerData.database);
  try {
    db.exec("PRAGMA busy_timeout = 2000");
    initialize(db);
    const statements = new LRUCache<string, StatementSync>({ max: 64 });
    function prepare(sql: string) {
      let statement = statements.get(sql);
      if (!statement) {
        statement = db.prepare(sql);
        statement.setReadBigInts(true);
        statements.set(sql, statement);
      }
      return statement;
    }
    return { db, prepare };
  } catch (error) {
    db.close();
    throw error;
  }
}

let store: ReturnType<typeof connect> | undefined;

export default function execute(job: Job): Result {
  if (job.kind === "close") {
    store?.db.close();
    store = undefined;
    return [];
  }
  store ??= connect();
  if (job.kind !== "query") return [];
  if (Atomics.load(job.canceled, 0)) return "canceled";
  if (job.deadline !== undefined && Date.now() >= job.deadline) return "expired";
  const binding = bindings.get(job.resource);
  if (!binding) throw new Error("Missing resource binding");
  try {
    const { sql, args } = statement(binding, job.action, "sqlite");
    return store
      .prepare(sql)
      .all(...args)
      .map((row) => decode(binding, row));
  } catch (error) {
    if (error instanceof Error && "errcode" in error && typeof error.errcode === "number") {
      const primary = error.errcode & 0xff;
      if (primary === 5 || primary === 6) return "busy";
      if (primary === 19) {
        if (error.message === "sf_reference_missing") return "missing";
        if (error.message === "sf_reference_in_use") return "referenced";
        if (binding.sql.uniqueIndexes.some((index) => error.message === index.conflict)) return "duplicate";
        return "constraint";
      }
    }
    throw error;
  }
}
