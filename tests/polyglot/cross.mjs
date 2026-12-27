import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { copyFile, readFile } from "node:fs/promises";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { pathToFileURL } from "node:url";
import { freePort, stop, waitForApp } from "../web/app.mjs";

// Everything, including the client modules, stays inside the isolated test
// root. Each SDK resolves its own dependencies and exact .build artifacts.
const root = process.argv[2];
assert(root);
const host = "127.0.0.1";
const clients = new Map();
for (const name of ["fullstack", "typescript"]) {
  const dest = join(root, name, "web", "cross-client.mjs");
  await copyFile(new URL("./client.mjs", import.meta.url), dest);
  clients.set(name, (await import(pathToFileURL(dest))).exercise);
}

const cancel = new AbortController();
for (const signal of ["SIGINT", "SIGTERM"]) {
  process.once(signal, () => cancel.abort(new Error(signal)));
}
for (const server of clients.keys()) {
  const go = server === "fullstack";
  const app = join(root, server);
  const database = join(root, server + ".db");
  if (go) {
    const db = new DatabaseSync(database);
    try {
      db.exec(await readFile(join(app, "internal/data/sql/migrations/001_create_stock_items.sql"), "utf8"));
    } finally {
      db.close();
    }
  }
  const port = await freePort();
  const env = {
    ...process.env, PORT: String(port), SF_HOST: host, SF_DEV_LOCAL: "1", SF_API_TOKEN: "", SF_TODO_TOKEN: "",
    SF_DATABASE: database, KRATOS_DATABASE_SOURCE: database, KRATOS_HTTP_ADDR: host + ":" + port,
    KRATOS_GRPC_ADDR: host + ":0",
  };
  delete env.SF_HTTP2_PORT;
  const base = "http://" + env.KRATOS_HTTP_ADDR + "/rpc";
  const child = spawn(go ? join(root, "server") : process.execPath, go ? [] : [".build/server/main.js"], {
    cwd: go ? app : join(app, "web"), env, detached: true,
  });
  const exited = new AbortController();
  const closed = new Promise((done) => child.once("close", (code, reason) => {
    exited.abort(new Error(server + " exited: " + (reason ?? code)));
    done();
  }));
  child.once("error", (err) => exited.abort(err));
  let tail = "";
  for (const s of [child.stdout, child.stderr]) s.on("data", (chunk) => { tail = (tail + chunk).slice(-4000); });
  const signal = AbortSignal.any([exited.signal, cancel.signal, AbortSignal.timeout(45000)]);
  let ready = false;
  try {
    await waitForApp({ signal, api: base + "/stock_item.v1.StockItemService/" },
      { list: "ListStockItems", items: "stockItems" });
    ready = true;
    for (const [sdk, execute] of clients) {
      await execute(base, sdk, join(root, "client"), signal);
      signal.throwIfAborted();
      console.log(sdk + " SDK + Go client → " + server + " server: binary CRUD, replay, cache and errors passed");
    }
  } catch (err) {
    console.error(tail);
    throw signal.reason ?? err;
  } finally {
    await stop(child, closed, ready);
  }
}
