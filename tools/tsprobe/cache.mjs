// Appended to probe.mjs. Give the compiled policy four isolated RPCs so a
// schema need not have a cacheable read, a write, or even a public service.
// Use real validation and Connect's in-process transport, never user handlers.
async function checkCache() {
  const rules = {
    Read: { cacheTtlSeconds: 60 }, Get: {},
    Write: { invalidatesCache: true }, Create: { idempotent: true, invalidatesCache: true },
  };
  const { file, typeName } = wkt.StringValueSchema;
  const desc = create(wkt.FileDescriptorProtoSchema, {
    syntax: "proto3", package: "probe", name: "probe/cache.proto", dependency: [file.proto.name],
    service: [{ name: "Cache", method: Object.keys(rules).map((name) => ({
      name, inputType: "." + typeName, outputType: "." + typeName,
    })) }],
  });
  const service = createFileRegistry(desc, () => file).getService("probe.Cache");
  const policies = {};
  for (const m of service.methods) {
    policies["/" + service.typeName + "/" + m.name] = {
      permissions: [], roles: [], scopeField: "", public: false, timeoutMs: 0, auditLog: false,
      rateScope: "", requestsPerMinute: 0, cacheTtlSeconds: 0, cacheKeyFields: [],
      idempotent: false, invalidatesCache: false, ...rules[m.name],
    };
  }
  // Relink only after the real app has closed. Do not modify its SDK or
  // inject the negative validator used by the authorization trials.
  expose("src/gen/sdk.js", { ...sdk, policies });
  for (const path of ["server/policy.js", "server/gen/validation.js", "@bufbuild/protovalidate"]) {
    modules.delete(path);
  }
  const { createPolicy } = await load("server/policy.js");
  let pause;
  const counts = new Map();
  async function handle({ value }, ctx) {
    const key = ctx.method.name + "/" + value;
    const attempt = (counts.get(key) ?? 0) + 1;
    counts.set(key, attempt);
    if (pause) {
      const blocked = pause;
      pause = undefined;
      blocked.started.resolve();
      await blocked.release.promise;
    }
    if (value === "retry" && attempt === 1) throw new ConnectError("retry", Code.Unavailable);
    return { value: key + "/" + attempt };
  }
  const gate = createPolicy({
    audit() {},
    async authenticate(ctx) {
      return { id: ctx.requestHeader.get("X-Probe-User"), permissions: [], roles: [], scopes: [] };
    },
  });
  const transport = createRouterTransport((router) => {
    for (const method of service.methods) router.rpc(method, handle);
  }, { router: gate });
  const client = createClient(service, transport);
  async function call(method, value, key, { timeoutMs = 3000, id = "first" } = {}) {
    let headers;
    const request = { "X-Probe-User": id };
    if (key) request["Idempotency-Key"] = key;
    const out = await client[method]({ value }, {
      timeoutMs, headers: request,
      onHeader(h) { headers = h; },
    });
    return [out.value, headers.get("X-Cache"), headers.get("X-Idempotency-Replay")];
  }
  // Hold the leader in its handler. A conflicting request must finish before
  // release. No clocks or delays are used to schedule the overlapping calls.
  async function concurrent(method, value, key, challenge) {
    const started = Promise.withResolvers(), release = Promise.withResolvers();
    pause = { started, release };
    const first = call(method, value, key);
    try {
      await Promise.race([started.promise, first.then(() => assert.fail("leader never reached handler"))]);
      const duplicate = call(method, value, key);
      const [a, b] = await Promise.all([first, duplicate, challenge().finally(release.resolve)]);
      return [a, b];
    } finally {
      release.resolve();
    }
  }
  const fault = (code, reason) => (err) =>
    err instanceof ConnectError && err.code === code && err.metadata.get("X-Error-Reason") === reason;

  assert.deepEqual(await call("read", "a"), ["Read/a/1", "MISS", null], "cache MISS");
  assert.deepEqual(await call("get", "a"), ["Get/a/1", null, null], "uncached GET");
  assert.deepEqual(await call("read", "a"), ["Read/a/1", "HIT", null], "cache HIT after GET");
  const reads = await concurrent("read", "b", undefined, () => call("write", "a"));
  assert.deepEqual(reads, [["Read/b/1", "MISS", null], ["Read/b/1", "MISS", null]], "coalesced reads");
  assert.deepEqual(await call("read", "a"), ["Read/a/2", "MISS", null], "write invalidation");
  assert.deepEqual(await call("read", "b"), ["Read/b/2", "MISS", null], "stale read refilled cache");

  const conflict = fault(Code.AlreadyExists, "IDEMPOTENCY_CONFLICT");
  // Bound the conflict before the leader's own timeout so waiting for that
  // leader cannot be misreported as an ordinary request deadline.
  const writes = await concurrent("create", "c", "shared", () =>
    assert.rejects(call("create", "different", "shared", { timeoutMs: 1000 }), conflict, "pending idempotency conflict"));
  const replay = ["Create/c/1", null, "true"];
  assert.deepEqual(writes, [["Create/c/1", null, null], replay], "coalesced writes");
  assert.deepEqual(await call("read", "a"), ["Read/a/3", "MISS", null], "idempotent write invalidation");
  assert.deepEqual(await call("create", "c", "shared"), replay, "idempotent replay");
  await assert.rejects(call("create", "different", "shared"), conflict, "completed idempotency conflict");
  assert.deepEqual(await call("read", "a"), ["Read/a/3", "HIT", null], "replay evicted cached read");
  const other = { id: "second" };
  assert.deepEqual(await call("read", "a", undefined, other), ["Read/a/4", "MISS", null], "cache principal isolation");
  assert.deepEqual(await call("create", "c", "shared", other), ["Create/c/2", null, null], "idempotency principal isolation");
  await assert.rejects(call("create", "retry", "retry"), { code: Code.Unavailable });
  await assert.doesNotReject(async () => {
    assert.deepEqual(await call("create", "retry", "retry"), ["Create/retry/2", null, null]);
  }, "failed key cleanup");
  assert.deepEqual(await call("create", "max", "k".repeat(256)), ["Create/max/1", null, null], "maximum key");
  await assert.rejects(call("create", "long", "k".repeat(257)),
    fault(Code.InvalidArgument, "INVALID_IDEMPOTENCY_KEY"), "oversized idempotency key");
  assert(!counts.has("Create/different") && !counts.has("Create/long"), "rejected write reached handler");
}
