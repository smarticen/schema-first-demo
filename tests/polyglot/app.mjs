import assert from "node:assert/strict";
import { once } from "node:events";
import { createServer } from "node:net";
import { setTimeout as pause } from "node:timers/promises";

export async function freePort() {
  const socket = createServer().listen(0, "127.0.0.1");
  await once(socket, "listening");
  const { port } = socket.address();
  await new Promise((done) => socket.close(done));
  return port;
}

export async function waitForApp({ api, signal }, { list, items }) {
  while (true) {
    signal.throwIfAborted();
    try {
      const response = await fetch(api + list, {
        method: "POST",
        headers: { "Content-Type": "application/json", "Connect-Protocol-Version": "1", "X-SF-Local": "1" },
        body: "{}",
        signal: AbortSignal.any([signal, AbortSignal.timeout(5000)]),
      });
      if (!response.ok) throw new Error(`${list}: HTTP ${response.status} ${await response.text()}`);
      const initial = await response.json();
      assert.deepEqual(initial[items] ?? [], [], "expected a fresh database");
      return;
    } catch (error) {
      if (error.cause?.code !== "ECONNREFUSED") throw error;
      await pause(250, undefined, { signal });
    }
  }
}

// The server runs in its own process group. Allow a graceful shutdown first.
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
