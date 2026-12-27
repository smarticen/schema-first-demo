import type { HandlerContext } from "@connectrpc/connect";
import { deadlineKey } from "./policy.js";
import { decode, identifier, type Table, tables } from "./record.js";
import { type Action, statement } from "./resource-query.js";
import type { Result } from "./resource-store.js";

interface Connection {
  query(
    sql: string,
    args?: (string | number)[],
  ): Promise<{ rows: Record<string, unknown>[]; affected?: number }>;
  release(destroy: boolean): void;
}

export interface Driver {
  dialect: "postgres" | "mysql";
  open(url: string, size: number): { acquire(): Promise<Connection>; close(): Promise<void> };
}

// Only stable SQLSTATEs and generated constraint names reach the RPC layer.
// Driver errors can contain column values and must not become public messages.
function failure(error: unknown, action: Action): Result {
  if (!(error instanceof Error)) throw error;
  const code = "code" in error ? error.code : undefined;
  const errno = "errno" in error ? error.errno : undefined;
  if (code === "23503" || errno === 1451 || errno === 1452) {
    return action.kind === "delete" || errno === 1451 ? "referenced" : "missing";
  }
  if (code === "23514" || errno === 3819) {
    return error.message.includes("sf_required__") ? "missing" : "constraint";
  }
  if (code === "23505" || errno === 1062) {
    const key =
      "constraint" in error ? String(error.constraint) : /for key '([^']+)'$/u.exec(error.message)?.[1];
    return key?.split(".").at(-1)?.startsWith("sf_unique__") ? "duplicate" : "constraint";
  }
  if (code === "22001" || code === "23502" || errno === 1406 || errno === 1048) return "constraint";
  if (code === "57014" || code === "PROTOCOL_SEQUENCE_TIMEOUT") return "expired";
  if (code === "40001" || code === "40P01" || code === "55P03" || errno === 1205 || errno === 1213)
    return "busy";
  throw error;
}

export async function openRemote({ dialect, open }: Driver, database: string) {
  const url = URL.parse(database);
  const valid =
    dialect === "mysql"
      ? url?.protocol === "mysql:"
      : url?.protocol === "postgres:" || url?.protocol === "postgresql:";
  if (!url?.hostname || !valid || url.pathname.length < 2) {
    throw new Error(`Set SF_DATABASE_URL or ATLAS_DATABASE_URL to a ${dialect} database URL.`);
  }
  const configured = process.env.SF_DB_POOL_SIZE || "16";
  const size = Number(configured);
  if (!/^\d+$/u.test(configured) || !Number.isSafeInteger(size) || size < 1) {
    throw new Error("SF_DB_POOL_SIZE must be a positive integer");
  }
  const pool = open(database, size);
  try {
    const client = await pool.acquire();
    try {
      for (const table of tables) {
        const columns = table.columns.map((f) => identifier(f.column, dialect));
        const projection = ["id", "status", "created_at", "updated_at", ...columns];
        await client.query(
          `SELECT ${projection.join(", ")} FROM ${identifier(table.resource.table, dialect)} WHERE 1 = 0`,
        );
      }
    } finally {
      client.release(false);
    }
  } catch (error) {
    await pool.close();
    throw error;
  }

  async function run(table: Table, ctx: HandlerContext, action: Action): Promise<Result> {
    const deadline = ctx.values.get(deadlineKey);
    const expired = () => deadline !== undefined && Date.now() >= deadline;
    const client = await pool.acquire();
    let transaction = false;
    let destroy = false;
    try {
      if (ctx.signal.aborted) return "canceled";
      if (expired()) return "expired";
      const { sql, args, id } = statement(table, action, dialect);
      if (id !== undefined) {
        await client.query("BEGIN");
        transaction = true;
      }
      // Bind BIGINT as exact decimal text. MySQL also expects integer LIMIT/OFFSET
      // parameters; its binary protocol normally encodes JS numbers as DOUBLE.
      const params = args.map((v, i) =>
        typeof v === "bigint" || (dialect === "mysql" && action.kind === "list" && i >= args.length - 2)
          ? String(v)
          : v,
      );
      let { rows, affected } = await client.query(sql, params);
      if (dialect === "mysql" && id !== undefined && affected) {
        const name = identifier(table.resource.table, dialect);
        ({ rows } = await client.query(`SELECT * FROM ${name} WHERE id = ?`, [id]));
      }
      const result = rows.map((row) => decode(table, row));
      if (ctx.signal.aborted) return "canceled";
      if (expired()) return "expired";
      if (transaction) {
        await client.query("COMMIT");
        transaction = false;
      }
      return result;
    } catch (error) {
      // A timed-out MySQL command may still be on the wire.
      destroy = error instanceof Error && "code" in error && error.code === "PROTOCOL_SEQUENCE_TIMEOUT";
      return failure(error, action);
    } finally {
      if (transaction && !destroy) {
        try {
          await client.query("ROLLBACK");
        } catch {
          destroy = true;
        }
      }
      client.release(destroy);
    }
  }
  return { dialect, run, close: pool.close };
}
