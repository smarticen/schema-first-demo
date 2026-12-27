import assert from "node:assert/strict";
import { test } from "node:test";
import { createBrowserClients, hostedServices, policies, services } from "../.build/src/gen/sdk.js";
import { catalog, InputError, initialJSON, operation, prepare } from "../.build/src/rpc.js";

test("the console lists only locally hosted, browser-compatible methods", () => {
  const clients = createBrowserClients({ baseUrl: "http://127.0.0.1/rpc" });
  const paths = [];
  for (const service of hostedServices) {
    assert.equal(service, services[service.typeName]);
    const methods = service.methods.filter((m) => ["unary", "server_streaming"].includes(m.methodKind));
    assert.deepEqual(
      Object.keys(clients[service.typeName]),
      methods.map((m) => m.localName),
    );
    for (const method of methods) paths.push(`/${service.typeName}/${method.name}`);
  }
  assert.deepEqual(
    catalog.flatMap(({ methods }) => methods.map(operation)),
    paths,
  );
});

test("each method prepares one typed input and honors cancellation without invoking the service", async () => {
  for (const { methods } of catalog) {
    for (const method of methods) {
      const done = new Error("observed");
      const policy = policies[operation(method)];
      const streaming = method.methodKind === "server_streaming";
      const { signal } = new AbortController();
      async function observe(descriptor, requestSignal, timeout, headers, input) {
        assert.equal(descriptor, method);
        assert.equal(requestSignal, signal);
        assert.equal(timeout, policy.timeoutMs || undefined);
        assert.equal(headers.has("Idempotency-Key"), policy.idempotent);
        const requests = streaming ? await Array.fromAsync(input) : [input];
        assert.equal(requests.length, 1);
        assert.equal(requests[0].$typeName, method.input.typeName);
        throw done;
      }
      assert.throws(() => prepare(method, "{"), InputError);
      const send = prepare(method, initialJSON(method.input));
      const transport = streaming ? { stream: observe } : { unary: observe };
      await assert.rejects(send(transport, signal, assert.fail), (error) => error === done);
      await assert.rejects(send(transport, AbortSignal.abort(), assert.fail), { name: "AbortError" });
    }
  }
});
