import { type DescMessage, isMessage } from "@bufbuild/protobuf";
import { Code, ConnectError, type HandlerContext } from "@connectrpc/connect";
import { Piscina } from "piscina";
import { type ResourceRecord, ResourceSchema } from "../src/gen/resource.js";
import { serviceError } from "../src/gen/sdk.js";
import { driver } from "./gen/resource_sql.js";
import { deadlineKey } from "./policy.js";
import { encode, invalid, type Table, tables } from "./record.js";
import { type Action, type ListRequest, page } from "./resource-query.js";
import { openRemote } from "./resource-remote.js";
import type { Job, Result } from "./resource-store.js";

function patch(table: Table, item: ResourceRecord | undefined, paths?: readonly string[]): Action {
  if (!item?.id || !paths?.length) return invalid(table, "id and update_mask are required");
  const full = paths.length === 1 && paths[0] === "*";
  const selected = new Set<string>();
  if (!full) {
    for (const name of paths) {
      const field = table.byName.get(name);
      if (field?.outputOnly) continue;
      if (!field || field.immutable) return invalid(table, "unknown or immutable update_mask path");
      selected.add(name);
    }
  }
  const values = table.columns.map((field) =>
    !field.outputOnly && !field.immutable && (full || selected.has(field.name))
      ? encode(table, item, field)
      : null,
  );
  if (values.every((value) => value === null)) return { kind: "get", id: item.id };
  return { kind: "update", id: item.id, values };
}

// One Piscina worker owns the SQLite connection and the prepared statement cache.
async function openSQLite(database: string) {
  const pool = new Piscina<Job, Result>({
    filename: new URL("./resource-store.js", import.meta.url).href,
    workerData: { database },
    minThreads: 1,
    maxThreads: 1,
    maxQueue: 256,
  });
  try {
    await pool.run({ kind: "open" });
  } catch (error) {
    await pool.destroy();
    throw error;
  }

  async function run(table: Table, ctx: HandlerContext, action: Action) {
    // Killing a running Piscina task would discard the worker's SQLite
    // handle. Let the worker skip canceled jobs before it executes SQL.
    const canceled = new Int32Array(new SharedArrayBuffer(Int32Array.BYTES_PER_ELEMENT));
    const cancel = () => Atomics.store(canceled, 0, 1);
    const job = pool.run({
      kind: "query",
      resource: table.resource.name,
      action,
      deadline: ctx.values.get(deadlineKey),
      canceled,
    });
    ctx.signal.addEventListener("abort", cancel, { once: true });
    try {
      return await job;
    } finally {
      ctx.signal.removeEventListener("abort", cancel);
    }
  }
  async function close() {
    try {
      await pool.run({ kind: "close" });
    } finally {
      await pool.close();
    }
  }
  return { dialect: "sqlite" as const, run, close };
}

// One shared handle bounds outstanding operations across every resource.
// Explicit SQLite databases let generated tests run without a live server.
async function openDatabase(database: string) {
  const store =
    !driver || database === ":memory:" || database.startsWith("sqlite:")
      ? await openSQLite(database.replace(/^sqlite:/u, ""))
      : await openRemote(driver, database);
  let closing: Promise<void> | undefined;
  const pending = new Set<Promise<Result>>();
  async function run(table: Table, ctx: HandlerContext, action: Action) {
    if (closing) throw new ConnectError("database closing", Code.Unavailable);
    if (pending.size >= 256) throw new ConnectError("database queue full", Code.ResourceExhausted);
    ctx.signal.throwIfAborted();
    const job = store.run(table, ctx, action);
    pending.add(job);
    try {
      const result = await job;
      switch (result) {
        case "expired":
          throw new ConnectError("deadline exceeded", Code.DeadlineExceeded);
        case "canceled":
          throw new ConnectError("canceled", Code.Canceled);
        case "busy":
          throw new ConnectError("database busy", Code.Unavailable);
        case "missing":
          throw serviceError(
            table.resource.service.typeName,
            "REFERENCE_MISSING",
            "referenced resource does not exist",
            Code.InvalidArgument,
          );
        case "referenced":
          throw serviceError(
            table.resource.service.typeName,
            "REFERENCE_IN_USE",
            "resource is referenced by an active record",
            Code.Aborted,
          );
        case "duplicate":
          throw serviceError(
            table.resource.service.typeName,
            "REFERENCE_DUPLICATE",
            "relationship already exists",
            Code.Aborted,
          );
        case "constraint":
          return invalid(table, "database constraint failed");
        default:
          return result;
      }
    } finally {
      pending.delete(job);
    }
  }

  async function drain() {
    await Promise.allSettled(pending);
    await store.close();
  }

  return {
    dialect: store.dialect,
    close() {
      closing ??= drain();
      return closing;
    },
    run,
  };
}
export type ResourceDatabase = Awaited<ReturnType<typeof openDatabase>>;
type StorageOptions = { database: string; resources?: ResourceDatabase };

// A standalone caller owns its handle. The registry opens services in order
// and closes the shared handle after all application handlers have drained.
export async function openResource<D extends DescMessage = typeof ResourceSchema>(
  source: string | StorageOptions,
  schema?: D,
) {
  const options: StorageOptions = typeof source === "string" ? { database: source } : source;
  const binding = tables.find(({ resource }) => resource.schema === (schema ?? ResourceSchema));
  if (!binding) throw new Error("Unknown resource schema");
  const table = binding;
  const { resource, columns } = table;
  options.resources ??= await openDatabase(options.database);
  const database = options.resources;
  function typed(row: ResourceRecord) {
    if (!isMessage(row, schema)) throw new Error("Database returned an unexpected message type");
    return row;
  }

  async function one(ctx: HandlerContext, action: Action) {
    const [row] = await database.run(table, ctx, action);
    if (!row) {
      throw serviceError(
        resource.service.typeName,
        `${resource.name.toUpperCase()}_NOT_FOUND`,
        `${resource.name} not found`,
        Code.NotFound,
      );
    }
    return typed(row);
  }

  return {
    close: database.close,
    create(ctx: HandlerContext, item?: ResourceRecord) {
      if (!isMessage(item, resource.schema)) return invalid(table, `${resource.name} is required`);
      const values = columns.filter((field) => !field.outputOnly).map((field) => encode(table, item, field));
      return one(ctx, { kind: "create", values });
    },
    get: (ctx: HandlerContext, id: string) => one(ctx, { kind: "get", id }),
    update: (ctx: HandlerContext, item?: ResourceRecord, paths?: readonly string[]) =>
      one(ctx, patch(table, item, paths)),
    remove: (ctx: HandlerContext, id: string) => one(ctx, { kind: "delete", id }),
    async list(ctx: HandlerContext, request: ListRequest) {
      const { query, size, next } = page(table, request, database.dialect);
      const found = await database.run(table, ctx, { kind: "list", query });
      return { rows: found.slice(0, size).map(typed), nextPageToken: found.length > size ? next : "" };
    },
  };
}
