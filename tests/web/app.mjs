import assert from "node:assert/strict";
import { execFile, spawn } from "node:child_process";
import { once } from "node:events";
import { cp, mkdtemp, rm } from "node:fs/promises";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { setTimeout as pause } from "node:timers/promises";
import { promisify } from "node:util";

const sf = process.env.SF_BIN ? resolve(process.env.SF_BIN) : "sf";
const host = "127.0.0.1";
export const headers = { "Content-Type": "application/json", "Connect-Protocol-Version": "1" };

export async function freePort() {
  const socket = createServer().listen(0, host);
  await once(socket, "listening");
  const { port } = socket.address();
  await new Promise((done) => socket.close(done));
  return port;
}

export async function rpc(app, method, input = {}) {
  const response = await fetch(app.api + method, {
    method: "POST",
    headers: { ...headers, "X-SF-Local": "1" },
    body: JSON.stringify(input),
    signal: AbortSignal.any([app.signal, AbortSignal.timeout(5000)]),
  });
  if (!response.ok) throw new Error(`${method}: HTTP ${response.status} ${await response.text()}`);
  return response.json();
}

export async function waitForApp(app, { list = "ListTodos", items = "todos", fresh = true }) {
  const signal = AbortSignal.any([app.signal, AbortSignal.timeout(300_000)]);
  while (true) {
    signal.throwIfAborted();
    try {
      const initial = await rpc({ ...app, signal }, list);
      if (fresh) assert.deepEqual(initial[items] ?? [], [], "expected a fresh database");
      return;
    } catch (error) {
      if (error.cause?.code !== "ECONNREFUSED") throw error;
      await pause(250, undefined, { signal });
    }
  }
}

// sf dev starts a compiler and an application. Give the CLI a chance to
// forward the interrupt, then reap the process group if startup got stuck.
export async function stop(child, closed, ready) {
  if (!child.pid) return;
  function group(signal) {
    try {
      process.kill(-child.pid, signal);
    } catch (error) {
      if (error.code !== "ESRCH") throw error;
    }
  }
  if (ready) child.kill("SIGINT");
  else group("SIGTERM");
  const timer = setTimeout(() => group("SIGKILL"), 15_000);
  try {
    await closed;
  } finally {
    clearTimeout(timer);
    group("SIGKILL");
  }
}

async function run(target, check, signal, starter) {
  const { args = [], model, service = "todo.v1.TodoService" } = starter;
  const root = await mkdtemp(join(tmpdir(), "sf-web-"));
  console.log(`[${target}] ${model ? "Protobuf" : ["sf new", ...args].join(" ")} + sf dev`);
  try {
    const env = { GOMAXPROCS: "2", ...process.env, TMPDIR: root };
    if (model) {
      await cp(model, join(root, "sample"), { recursive: true });
    } else {
      await promisify(execFile)(sf, ["new", "sample", "--target", target, ...args], { cwd: root, env, signal });
    }
    await starter.prepare?.(join(root, "sample"));
    const port = await freePort();
    const origin = `http://${host}:${port}`;
    Object.assign(env, {
      PORT: String(port), SF_HOST: host, SF_DEV_LOCAL: "1", SF_TODO_TOKEN: "", SF_API_TOKEN: "", SF_DATABASE: "../data/check.db",
      SF_TODO_DB: "../data/check.db", KRATOS_DATABASE_SOURCE: "./data/check.db",
      KRATOS_HTTP_ADDR: `${host}:${port}`, KRATOS_GRPC_ADDR: `${host}:0`,
    });
    delete env.SF_HTTP2_PORT;
    signal.throwIfAborted();
    const dev = model ? ["dev", "--target", target, "--out", starter.out ?? join(root, "app")] : ["dev"];
    if (starter.db) {
      dev.push("--db", starter.db);
      Object.assign(env, starter.databaseEnv);
    }
    const child = spawn(sf, dev, { cwd: join(root, "sample"), env, detached: true });
    let tail = "";
    let ready = false;
    const exited = new AbortController();
    const closed = new Promise((done) => child.once("close", (code, reason) => {
      exited.abort(new Error(`sf dev exited: ${reason ?? code}`));
      done();
    }));
    child.once("error", (error) => exited.abort(error));
    for (const stream of [child.stdout, child.stderr]) {
      stream.on("data", (chunk) => { if (!ready) tail = (tail + chunk).slice(-4000); });
    }
    const app = {
      target, origin, api: `${origin}/rpc/${service}/`,
      signal: AbortSignal.any([signal, exited.signal]),
    };
    try {
      await waitForApp(app, starter);
      ready = true;
      await check(app);
      app.signal.throwIfAborted();
    } catch (error) {
      if (!ready && !signal.aborted) console.error(tail);
      throw app.signal.reason ?? error;
    } finally {
      await stop(child, closed, ready);
    }
  } finally {
    await rm(root, { recursive: true, force: true, maxRetries: 3 });
  }
}

export async function checkApps(check, starter = {}) {
  const supported = ["fullstack", "typescript"];
  const targets = process.argv.length > 2 ? process.argv.slice(2) : supported;
  assert.ok(targets.every((target) => supported.includes(target)), "expected fullstack or typescript");
  const cancel = new AbortController();
  const interrupt = (signal) => {
    process.exitCode = signal === "SIGINT" ? 130 : 143;
    cancel.abort(new Error(signal));
  };
  process.on("SIGINT", interrupt);
  process.on("SIGTERM", interrupt);
  try {
    for (const target of targets) await run(target, check, cancel.signal, starter);
  } catch (error) {
    if (!cancel.signal.aborted) throw error;
  } finally {
    process.off("SIGINT", interrupt);
    process.off("SIGTERM", interrupt);
  }
}
