import assert from "node:assert/strict";
import autocannon from "autocannon";
import { checkApps, headers, rpc } from "./app.mjs";

async function sample(app, duration) {
  app.signal.throwIfAborted();
  const run = autocannon({
    url: app.api + "ListTodos",
    method: "POST",
    headers,
    body: "{}",
    connections: 32,
    pipelining: 1,
    duration,
    verifyBody(body) {
      try {
        const { todos } = JSON.parse(body);
        return Array.isArray(todos) && todos.length === 4;
      } catch {
        return false;
      }
    },
  });
  const interrupt = () => run.stop();
  app.signal.addEventListener("abort", interrupt, { once: true });
  try {
    const report = await run;
    app.signal.throwIfAborted();
    const { errors, non2xx, timeouts, mismatches } = report;
    assert.deepEqual({ errors, non2xx, timeouts, mismatches }, {
      errors: 0, non2xx: 0, timeouts: 0, mismatches: 0,
    });
    assert.ok(report["2xx"] > 0, "no successful requests");
    return report;
  } finally {
    app.signal.removeEventListener("abort", interrupt);
  }
}

await checkApps(async (app) => {
  for (let i = 1; i <= 4; i++) await rpc(app, "CreateTodo", { todo: { title: `检查计划 ${i}` } });
  assert.equal((await rpc(app, "ListTodos")).todos.length, 4);
  await sample(app, 2);
  const report = await sample(app, 10);
  console.log(JSON.stringify({
    target: app.target,
    duration: report.duration,
    connections: report.connections,
    success: report["2xx"],
    rps: report.requests.average,
    p50Ms: report.latency.p50,
    p97_5Ms: report.latency.p97_5,
    p99Ms: report.latency.p99,
    errors: report.errors,
    non2xx: report.non2xx,
    timeouts: report.timeouts,
    mismatches: report.mismatches,
  }));
});
