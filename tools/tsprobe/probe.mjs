// Executed with cwd=web. Recompile the configured project without writing
// into it. Inspect the files npm start sees only after checking freshness.
import assert from "node:assert/strict";
import { EventEmitter } from "node:events";
import { existsSync, readFileSync } from "node:fs";
import { dirname, posix, relative, resolve, sep } from "node:path";
import vm from "node:vm";
import { API } from "typescript/sync";
import { createFileSystemLayer } from "typescript/fs";
import { create, createFileRegistry, createRegistry, fromBinary, mergeFromBinary, ScalarType, toBinary } from "@bufbuild/protobuf";
import { reflect } from "@bufbuild/protobuf/reflect";
import * as wkt from "@bufbuild/protobuf/wkt";
import { safeIdentifier } from "@bufbuild/protoplugin";
import { Code, ConnectError, createClient, createRouterTransport } from "@connectrpc/connect";
import { createFetchHandler } from "@connectrpc/connect/protocol";
import { createConnectTransport } from "@connectrpc/connect-web";

const node = process.argv[1] === "node";
const sdkOnly = process.argv[1] === "sdk";

// The browser filter has two independent parts: the erased Pick<> type
// and the methods removed from the JS object. Observe both.
function clientTypes({ checker, program }) {
  const file = program.getSourceFile(resolve(sdkOnly ? "sdk.ts" : "src/gen/sdk.ts"));
  assert(file, "missing SDK source");
  const exports = checker.getExportsOfModule(checker.getSymbolOfNode(file));
  function clients(name) {
    const symbol = exports.find((s) => s.name === name);
    assert(symbol, "missing " + name);
    const [signature] = checker.getTypeOfSymbol(symbol).getCallSignatures();
    const services = signature.getReturnType().getProperties();
    return Object.fromEntries(services.map((s) => [
      s.name, checker.getTypeOfSymbol(s).getProperties().map((m) => m.name).sort(),
    ]));
  }
  return { all: clients("createClients"), browser: clients("createBrowserClients") };
}

function compile() {
  const config = resolve("tsconfig.json");
  const api = new API({ runExternalCode: false });
  try {
    // Standalone applications receive sources, with no project config or JS
    // build. Give their in-memory emit the same module paths as a full project.
    const fileSystem = sdkOnly ? createFileSystemLayer([[config, JSON.stringify({
      compilerOptions: {
        target: "ES2022", module: "ESNext", moduleResolution: "Bundler",
        lib: ["ES2022", "DOM", "DOM.Iterable"], types: [], jsx: "react-jsx",
        strict: true, verbatimModuleSyntax: true, noEmitOnError: true,
        noUncheckedIndexedAccess: true, skipLibCheck: true,
        rootDir: ".", outDir: ".build/src/gen",
      },
      include: ["**/*.ts", "**/*.tsx"],
    })]]) : undefined;
    const snap = api.createSnapshot({ openProjects: [config], fileSystem });
    const project = snap.getConfiguredProject(config);
    assert(project, "cannot open " + config);
    const { program } = project;
    const emit = program.emitToString();
    const error = emit.diagnostics[0] ?? program.getSyntacticDiagnostics()[0] ??
      program.getSemanticDiagnostics()[0];
    if (error) {
      const file = error.fileName ? relative(process.cwd(), error.fileName) : config;
      const line = error.startPosition ? ":" + (error.startPosition.line + 1) : "";
      throw new Error(file + line + " TS" + error.code + ": " + error.text);
    }
    assert(!emit.emitSkipped, "TypeScript emit skipped, check " + config);
    const sources = new Map();
    for (const [file, output] of emit.outputFiles) {
      const path = relative(resolve(".build"), file).split(sep).join("/");
      if (!path.endsWith(".js") || !(path.startsWith("src/gen/") ||
        (node && path.startsWith("server/")))) continue;
      if (!sdkOnly) {
        assert(readFileSync(file, "utf8") === output.text, "stale .build/" + path + ", rebuild TypeScript");
      }
      sources.set(path, output.text);
    }
    const types = clientTypes(project);
    snap.dispose();
    return { sources, types };
  } finally {
    api.close();
  }
}

const { sources, types } = compile();
const clients = new WeakMap();
function observeClient(service, transport) {
  const client = createClient(service, transport);
  clients.set(client, { service, transport, methods: { ...client } });
  return client;
}

let exchange;
const browserOptions = Object.freeze({
  baseUrl: "https://probe.invalid/rpc",
  fetch(url, init) {
    assert(exchange?.web && url === browserOptions.baseUrl + exchange.path && init.method === "POST",
      "unexpected browser request " + exchange?.path);
    return exchange.fetch(new Request(url, init));
  },
});
let browserTransport;
// Protobuf binary carries unknown tags. JSON has no equivalent guarantee.
function checkBinary(options, where) {
  const { readUnknownFields = true, writeUnknownFields = true } = options?.binaryOptions ?? {};
  assert(readUnknownFields && writeUnknownFields, "binary unknown fields disabled in " + where);
}
function observeBrowserTransport(options) {
  checkBinary(options, "browser transport");
  assert(options.baseUrl === browserOptions.baseUrl && options.fetch === browserOptions.fetch &&
    options.useBinaryFormat === true, "incorrect browser transport options");
  browserTransport = createConnectTransport(options);
  return browserTransport;
}

// Replace application imports at the generated registry boundary. Identity
// tokens, not positions or local variable names, track each actual binding.
const handlers = new Map();
// Consume uploads so a streaming policy must check the first frame. No
// application implementation is imported, even if a broken gate lets us in.
async function rejectUnchecked(input) {
  if (input[Symbol.asyncIterator]) await input[Symbol.asyncIterator]().next();
  throw new ConnectError("unchecked request", Code.Aborted);
}
async function* rejectUncheckedStream(input) {
  await rejectUnchecked(input);
}
function openHandler(service) {
  return async (options) => {
    const token = Object.fromEntries(services.get(service).methods.map((m) => [
      m.localName, (m.proto.serverStreaming ? rejectUncheckedStream : rejectUnchecked).bind(undefined),
    ]));
    handlers.set(token, { service, options, methods: { ...token } });
    return { service: token, close() { assert(handlers.delete(token), service); } };
  };
}

const kernels = new Map();
const stages = new Map();
const tails = new Map();
function pipelineOutput(schema) {
  const tail = {};
  tails.set(tail, schema);
  return tail;
}
function openStage(options, handle, next, actor = false) {
  const service = kernels.get(handle);
  assert(service, "unknown kernel function");
  assert.equal(!!options.state, actor, "invalid actor state for " + service);
  const slot = { send() {}, close() {} };
  stages.set(slot.send, { service, options, next, slot });
  return slot;
}

// Trace the actual partition closure, including the field selected through
// Protobuf-ES and the divisor of the FNV-1a hash. No source defaults here.
let partition, fnv1a;
function observeReflect(schema, message) {
  const ref = reflect(schema, message);
  if (!partition) return ref;
  assert(schema === partition.command && message === partition.message, "wrong partition input");
  return {
    fields: ref.fields,
    get(field) {
      assert(field.fieldKind === "scalar" && field.scalar === ScalarType.STRING, "invalid partition key");
      partition.keyField = field.name;
      ref.set(field, partition.key);
      return ref.get(field);
    },
  };
}

function observeWorker(service, options) {
  const { command, state, capacity, block } = options;
  assert(command?.kind === "message" && (!state || state.kind === "message"), "invalid worker " + service);
  const worker = {
    service, input: command.typeName, state: state?.typeName ?? "",
    parallelism: state ? 1 : options.parallelism, capacity, block, shards: 1, keyField: "",
  };
  assert(Number.isSafeInteger(capacity) && capacity > 0 && typeof block === "boolean" &&
    Number.isSafeInteger(worker.parallelism) && worker.parallelism > 0, "invalid mailbox for " + service);
  if (!options.partition) return worker;
  partition = { command, message: reflect(command).message, key: "租户-42" };
  context.BigInt = (count) => {
    partition.shards = count;
    return BigInt(count);
  };
  try {
    const actual = options.partition(partition.message);
    const { key, keyField, shards } = partition;
    assert(keyField && partition.hashed && Number.isSafeInteger(shards) && shards > 0,
      "invalid partition for " + service);
    assert.equal(actual, Number(fnv1a(key, { size: 64 }) % BigInt(shards)), "shard mapping for " + service);
    return { ...worker, keyField, shards };
  } finally {
    delete context.BigInt;
    partition = undefined;
  }
}

// Restrict linking to generated modules and the server's composition root.
// Never load main.js, user handlers, kernels or front-end code.
const modules = new Map();
const context = vm.createContext({ AbortController, AbortSignal, Buffer, Headers, performance, setTimeout, clearTimeout });
const packages = new Set([
  "@bufbuild/protobuf", "@bufbuild/protobuf/codegenv2", "@bufbuild/protobuf/wkt",
  "@bufbuild/protobuf/reflect", "@bufbuild/protovalidate", "@casl/ability",
  "@connectrpc/connect", "@connectrpc/connect-web", "@sindresorhus/fnv1a",
  "node:crypto", "limiter", "lru-cache",
]);

function expose(path, bindings) {
  const mod = new vm.SyntheticModule(Object.keys(bindings), function () {
    for (const [key, value] of Object.entries(bindings)) this.setExport(key, value);
  }, { context, identifier: path });
  modules.set(path, mod);
  return mod;
}

async function moduleFor(path) {
  if (modules.has(path)) return modules.get(path);
  const options = { context, identifier: path };
  let bindings;
  if (packages.has(path)) {
    bindings = await import(path);
    if (path === "@casl/ability") {
      // CASL's Mongo parser checks for host-realm plain objects. Copy only
      // generated rule data across the VM boundary, keeping the real matcher.
      const { createMongoAbility } = bindings;
      bindings = { ...bindings, createMongoAbility: (rules, options) => createMongoAbility(structuredClone(rules), options) };
    }
    if (path === "@connectrpc/connect") bindings = { ...bindings, createClient: observeClient };
    if (path === "@connectrpc/connect-web") bindings = { ...bindings, createConnectTransport: observeBrowserTransport };
    if (path === "@bufbuild/protobuf/reflect") bindings = { ...bindings, reflect: observeReflect };
    if (path === "@sindresorhus/fnv1a") {
      fnv1a = bindings.default;
      bindings = { default(key, opts) {
        // The low bits of 32- and 64-bit FNV can coincide for small shard counts.
        assert(key === partition?.key && opts?.size === 64, "incorrect partition hash");
        partition.hashed = true;
        return fnv1a(key, opts);
      } };
    }
  } else {
    assert(sources.has(path), "missing TypeScript output " + path);
    const handler = /^server\/handlers\/([\w.]+)\.js$/.exec(path);
    const kernel = /^server\/cells\/([\w.]+)\.js$/.exec(path);
    if (handler) {
      bindings = { open: openHandler(handler[1]) };
    } else if (kernel) {
      const handle = () => {};
      kernels.set(handle, kernel[1]);
      bindings = { handle };
    } else if (path === "server/gen/cell_runtime.js") {
      bindings = { openStage, openActor: (opts, handle) => openStage(opts, handle, undefined, true) };
    } else if (path === "server/gen/pipeline.js") {
      bindings = { pipelineOutput, pipelineStage: openStage };
    } else {
      assert((path.startsWith("src/gen/") && (path.endsWith("_pb.js") || path.endsWith("_connectquery.js"))) ||
        ["src/gen/sdk.js", "src/gen/resource.js", "server/gen/registry.js", "server/gen/cells.js", "server/gen/validation.js",
          "server/app.js", "server/policy.js", "server/auth.js", "server/cache.js"].includes(path),
        "unexpected module " + path);
      const mod = new vm.SourceTextModule(sources.get(path), options);
      modules.set(path, mod);
      return mod;
    }
  }
  return expose(path, bindings);
}
async function load(path) {
  const mod = await moduleFor(path);
  if (mod.status === "unlinked") {
    await mod.link((specifier, from) => moduleFor(specifier.startsWith(".")
      ? posix.join(posix.dirname(from.identifier), specifier) : specifier));
  }
  if (mod.status === "linked") await mod.evaluate({ timeout: 5000 });
  return mod.namespace;
}

const files = Object.create(null);
const builtins = [];
// Walk the real ES import graph. Validation metadata alone imports descriptor.proto
// and other WKTs, but only types used on the application's wire are evidence.
const { Refs: refs, Starter: starter, Wire: wire, Grants: declarations } = JSON.parse(readFileSync(0, "utf8"));
function sample(schema) {
  return fromBinary(schema, Buffer.from(wire[schema.typeName], "base64"));
}
const wanted = new Set(Object.values(wkt).filter((d) => d?.file && refs[d.typeName]).map((d) => d.file));
const visited = new Set();
function observeFile(file) {
  if (visited.has(file)) return;
  visited.add(file);
  const builtin = wanted.delete(file);
  if (builtin) builtins.push(file.proto.name);
  if (builtin || sources.has("src/gen/" + file.name + "_pb.js")) {
    assert(!Object.hasOwn(files, file.proto.name), "duplicate file descriptor " + file.proto.name);
    files[file.proto.name] = Buffer.from(toBinary(wkt.FileDescriptorProtoSchema, file.proto)).toString("base64");
  }
  for (const dep of file.dependencies) observeFile(dep);
}
const services = new Map();
for (const path of sources.keys()) {
  if (!path.startsWith("src/gen/") || !path.endsWith("_pb.js")) continue;
  const descriptors = Object.values(await load(path)).filter((d) => d?.kind === "file");
  assert.equal(descriptors.length, 1, "expected one file descriptor in " + path);
  const [file] = descriptors;
  assert.equal(path, "src/gen/" + file.proto.name.replace(/\.proto$/, "_pb.js"));
  observeFile(file);
  for (const service of file.services) services.set(service.typeName, service);
}
assert(!wanted.size, "missing imported WKT: " + [...wanted].map((file) => file.proto.name).join(", "));

// Observe the compiled table before calling its constructor. The model proof
// compares that table to the source; these checks cover the actual response.
function observeFaults(sdk, responses) {
  assert(Array.isArray(sdk.errorContracts), "missing SDK errorContracts array");
  assert(typeof sdk.rpcError === "function", "missing SDK rpcError function");
  assert(typeof sdk.serviceError === "function", "missing SDK serviceError function");
  const int32 = (n) => Number.isInteger(n) && n >= -0x80000000 && n <= 0x7fffffff;
  const seen = new Set();
  const faults = Array.from(sdk.errorContracts, (contract, i) => {
    const f = { ...contract };
    assert(Object.keys(f).length === 10 && typeof f.enum === "string" && f.enum && !f.enum.startsWith(".") &&
      typeof f.name === "string" && f.name && typeof f.reason === "string" && f.reason &&
      int32(f.number) && Number.isInteger(f.status) && f.status >= 0 && f.status <= 0xffffffff &&
      Number.isInteger(f.grpcCode) && f.grpcCode >= 1 && f.grpcCode <= Code.Unauthenticated &&
      typeof f.message === "string" && typeof f.i18nKey === "string" &&
      typeof f.retryable === "boolean" && int32(f.faultClass), "invalid SDK errorContracts[" + i + "]");
    const key = f.enum + "." + f.name;
    assert(!seen.has(key), "duplicate SDK error contract " + key);
    seen.add(key);
    return f;
  });
  const fallback = "probe fallback";
  // Connect serializes details (including debug fields) independently of
  // the redacted message. The generated helpers declare no extra payload.
  function checkPayload(method, error, allowed = []) {
    assert(error instanceof ConnectError, method + " did not return a ConnectError");
    assert(error.details.length === 0, "unexpected " + method + " details");
    for (const [key, value] of error.metadata) {
      assert(value && allowed.includes(key), "unexpected " + method + " metadata");
    }
  }
  for (const [i, f] of faults.entries()) {
    const key = f.enum + "." + f.name;
    const code = f.status === 409 && f.reason === "IDEMPOTENCY_CONFLICT" ? Code.AlreadyExists : f.grpcCode;
    const hidden = code === Code.Internal || code === Code.Unknown;
    const safe = /^[\x20-\x7e]+$/.test(f.i18nKey) && f.i18nKey === f.i18nKey.trim();
    function verify(method, error) {
      checkPayload(method, error, ["x-error-reason", "x-i18n-key", "x-retryable", "x-fault-class"]);
      assert(error.code === code, "incorrect " + method + " code for " + key);
      // Keep raw messages out of diagnostics, including when redaction fails.
      assert(error.rawMessage === (hidden ? "internal server error" : f.message),
        "incorrect " + method + " message for " + key);
      for (const [name, value] of [
        ["X-Error-Reason", f.reason],
        ["X-I18n-Key", safe ? f.i18nKey : null],
        ["X-Retryable", f.retryable ? "true" : null],
        ["X-Fault-Class", f.faultClass ? String(f.faultClass) : null],
      ]) {
        assert(error.metadata.get(name) === value, "incorrect " + method + " " + name + " for " + key);
      }
    }
    const reply = sdk.rpcError(sdk.errorContracts[i]);
    verify("rpcError", reply);
    responses.push({ enum: f.enum, name: f.name, code: reply.code, message: reply.rawMessage,
      reason: reply.metadata.get("X-Error-Reason") ?? "", i18nKey: reply.metadata.get("X-I18n-Key") ?? "",
      retryable: reply.metadata.get("X-Retryable") ?? "", faultClass: reply.metadata.get("X-Fault-Class") ?? "" });
    const miss = code === Code.NotFound ? Code.InvalidArgument : Code.NotFound;
    // A service shares the enum's package, never its fully qualified name.
    verify("serviceError", sdk.serviceError(f.enum + "Service", f.name, fallback, miss));
  }
  // A name from a different package must not resolve to a local contract.
  let pkg = "sf_probe";
  while (faults.some((f) => f.enum.startsWith(pkg + "."))) pkg += "_";
  const reason = faults[0]?.name ?? "NOT_DECLARED";
  const miss = sdk.serviceError(pkg + ".Service", reason, fallback, Code.NotFound);
  assert(miss instanceof ConnectError && miss.code === Code.NotFound &&
    miss.rawMessage === fallback && miss.metadata.get("X-Error-Reason") === reason,
    "incorrect serviceError fallback");
  checkPayload("serviceError fallback", miss, ["x-error-reason"]);
  for (const code of [Code.Internal, Code.Unknown]) {
    const hidden = sdk.serviceError(pkg + ".Service", "invalid\r\nheader", fallback, code);
    assert(hidden instanceof ConnectError && hidden.code === code && hidden.rawMessage === "internal server error" &&
      !hidden.metadata.has("X-Error-Reason"), "unsafe serviceError fallback");
    checkPayload("serviceError fallback", hidden);
  }
  const collision = sdk.rpcError({ enum: pkg + ".Fault", name: "IDEMPOTENCY_CONFLICT", number: 1,
    reason: "IDEMPOTENCY_CONFLICT", status: 500, grpcCode: Code.Internal, message: fallback, i18nKey: "",
    retryable: false, faultClass: 0 });
  assert(collision instanceof ConnectError && collision.code === Code.Internal &&
    collision.rawMessage === "internal server error", "unsafe rpcError reason collision");
  checkPayload("rpcError", collision, ["x-error-reason"]);
  return faults;
}

const sdk = await load("src/gen/sdk.js");
// Compare the compiled SDK against the independently read descriptor, even
// in browser mode where this probe has no local Node middleware to exercise.
const roleTable = new Map((declarations ?? []).map(g => [g.Name, g]));
for (const [name, g] of roleTable) {
  const resolved = sdk.resolvePrincipal({ id: "probe", roles: [name] });
  assert.deepEqual([...resolved.roles].sort(), [...g.Roles].sort(), "incorrect roles for " + name);
  assert.deepEqual([...resolved.permissions].sort(), [...(g.Permissions ?? [])].sort(), "incorrect grants for " + name);
}
const names = Object.keys(sdk.services).sort();
const supplied = {};
const all = sdk.createClients(supplied);
const browser = sdk.createBrowserClients(browserOptions);
assert.deepEqual(Object.keys(all).sort(), names, "SDK service keys");
assert.deepEqual(Object.keys(browser).sort(), names, "browser service keys");
assert.deepEqual(Object.keys(types.all).sort(), names, "SDK service types");
assert.deepEqual(Object.keys(types.browser).sort(), names, "browser service types");
const responses = [];
const result = { files, builtins, services: names, sdk: [], browser: [], faults: observeFaults(sdk, responses), responses };
const operations = new Map();
for (const name of names) {
  const service = services.get(name);
  assert(service && sdk.services[name] === service, "incorrect ES service " + name);
  for (const [client, web] of [[all[name], false], [browser[name], true]]) {
    const observed = clients.get(client);
    assert(observed?.service === service, "incorrect client for " + name);
    assert(observed.transport && observed.transport === (web ? browserTransport : supplied),
      "incorrect client transport for " + name);
    const methods = [];
    for (const m of service.methods) {
      const clientStream = ["client_streaming", "bidi_streaming"].includes(m.methodKind);
      if (web && clientStream) continue;
      methods.push(m.localName);
      const operation = "/" + name + "/" + m.name;
      assert(typeof client[m.localName] === "function" &&
        client[m.localName] === observed.methods[m.localName], "missing or rebound " + operation);
      const policy = sdk.policies[operation];
      assert(policy && Array.isArray(policy.permissions) && Array.isArray(policy.roles) &&
        Array.isArray(policy.cacheKeyFields) && typeof policy.invalidatesCache === "boolean", "missing or incomplete policy " + operation);
      const endpoint = {
        service: name, method: m.name, input: m.input.typeName, output: m.output.typeName,
        clientStream, serverStream: ["server_streaming", "bidi_streaming"].includes(m.methodKind), policy,
      };
      if (!web) operations.set(operation, { method: m, endpoint });
      (web ? result.browser : result.sdk).push(endpoint);
    }
    assert.deepEqual(Object.keys(client).sort(), methods.sort(), "unexpected client methods for " + name);
    assert.deepEqual((web ? types.browser : types.all)[name], methods, "declared client type for " + name);
  }
}
assert.deepEqual(Object.keys(sdk.policies).sort(), [...operations.keys()].sort(), "SDK policy keys");

// React consumes Connect Query descriptors directly, bypassing createClients.
// Check identity, not just RPC signatures: two { id } requests can do very
// different things. Use the same identifier escaping as protoc-gen-connect-query.
const queries = new Set([...sources.keys()].filter((p) => p.startsWith("src/gen/") && p.endsWith("_connectquery.js")));
for (const name of names) {
  const service = services.get(name);
  const path = "src/gen/" + service.file.name + "-" + service.name + "_connectquery.js";
  const unary = service.methods.filter((m) => m.methodKind === "unary");
  if (!queries.delete(path)) {
    assert(!unary.length, "missing Connect Query module " + path);
    continue;
  }
  const bindings = await load(path);
  for (const method of unary) {
    const key = safeIdentifier(method.localName);
    assert(bindings[key] === method, "incorrect Connect Query binding for " + name + "/" + method.name);
  }
  assert.equal(Object.keys(bindings).length, unary.length, "extra Connect Query bindings in " + path);
}
assert(!queries.size, "unexpected Connect Query modules: " + [...queries].join(", "));

// Pair the emitted SDK and service binder over Connect's in-memory HTTP
// transport. Web calls use Fetch against the same handlers. No user RPC runs.
// Stream frames differ even for google.protobuf.Empty: the first carries
// the dynamicpb sample's unknown tag, the second omits it.
async function checkDispatch() {
  function frames(schema, stream) {
    const messages = [sample(schema)];
    if (stream) {
      const second = sample(schema);
      delete second.$unknown;
      messages.push(second);
    }
    return messages;
  }
  function encode(schema, messages) {
    return messages.map((m) => [m.$typeName, Buffer.from(toBinary(schema, m))]);
  }
  async function collect(value, stream) {
    if (!stream) return [value];
    const out = [];
    for await (const frame of value) {
      assert(out.length < 2, "unexpected extra stream frame " + exchange.path);
      out.push(frame);
    }
    return out;
  }
  function responder(method) {
    async function receive(request, ctx) {
      const current = exchange;
      const input = await collect(request, method.proto.clientStreaming);
      current.calls.push({ method, invoked: ctx.method, frames: encode(method.input, input) });
      return current.replies;
    }
    return method.proto.serverStreaming
      ? async function* (request, ctx) { yield* await receive(request, ctx); }
      : async (request, ctx) => (await receive(request, ctx))[0];
  }
  const implementations = Object.fromEntries(names.map((name) => [
    name, Object.fromEntries(services.get(name).methods.map((m) => [m.localName, responder(m)])),
  ]));
  const endpoints = new Map();
  const transport = createRouterTransport((router) => {
    sdk.registerServices(router, implementations);
    for (const handler of router.handlers) {
      const { requestPath: path, method } = handler;
      assert(!endpoints.has(path) && operations.get(path)?.method === method, "incorrect SDK route " + path);
      endpoints.set(path, createFetchHandler(handler));
    }
  });
  const sdkClients = sdk.createClients(transport);
  async function* upload(messages) { yield* messages; }
  for (const [path, { method, endpoint }] of operations) {
    assert(endpoints.has(path), "missing SDK route " + path);
    for (const web of endpoint.clientStream ? [false] : [false, true]) {
      const label = web ? "browser" : "SDK";
      const client = (web ? browser : sdkClients)[method.parent.typeName];
      const input = frames(method.input, endpoint.clientStream);
      const replies = frames(method.output, endpoint.serverStream);
      const wantInput = encode(method.input, input), wantOutput = encode(method.output, replies);
      exchange = { web, path, fetch: endpoints.get(path), calls: [], replies };
      const body = endpoint.clientStream ? upload(input) : input[0];
      const reply = await client[method.localName](body, { timeoutMs: 5000 });
      const output = await collect(reply, endpoint.serverStream);
      const [call] = exchange.calls;
      assert(exchange.calls.length === 1 && call.method === method && call.invoked === method,
        label + " dispatched wrong RPC " + path);
      assert.deepEqual(call.frames, wantInput, label + " changed binary request " + path);
      assert.deepEqual(encode(method.output, output), wantOutput, label + " changed binary response " + path);
      exchange = undefined;
    }
  }
}

// The generic CRUD UI uses a separate generated facade. Drive all five
// actions through Connect's real client, terminating at an in-memory transport.
async function checkResource(model) {
  const { ResourceSchema: schema, ResourceService: service, resource, resourceClient } =
    await load("src/gen/resource.js");
  assert(service === services.get(model.Service) && schema.typeName === model.Message &&
    resource.name === model.Domain && resource.table === model.Table, "incorrect resource binding");
  const fields = schema.fields.filter((f) => !["id", "status", "created_at", "updated_at"].includes(f.name));
  assert.equal(resource.fields.length, fields.length, "incorrect resource field count");
  for (const [i, field] of fields.entries()) {
    const actual = resource.fields[i];
    const kind = field.message?.typeName === "google.protobuf.Timestamp" ? "timestamp" :
      ScalarType[field.scalar]?.toLowerCase();
    assert(actual.name === field.name && actual.localName === field.localName && actual.kind === kind,
      "incorrect resource field " + field.name);
  }
  const options = { signal: new AbortController().signal };
  const id = "probe-id", value = { id }, paths = [fields[0].name];
  const calls = [];
  const client = resourceClient({
    async unary(method, signal, _timeout, _headers, body) {
      assert(signal === options.signal, "resource client lost call options");
      calls.push({ method, body });
      const items = method.output.fields.find((f) => f.name === model.Table && f.message === schema);
      return { message: items ? { [items.localName]: [value], nextPageToken: "next" } : value };
    },
  });
  for (const [action, verb, args] of [
    ["get", "Get", [id]], ["remove", "Delete", [id]], ["list", "List", ["page"]],
    ["create", "Create", [value]], ["update", "Update", [value, paths]],
  ]) {
    const reply = await client[action](...args, options);
    const error = "incorrect resource RPC for " + model.Service + "." + action;
    assert.equal(calls.length, 1, error);
    const { method, body } = calls.pop();
    assert(method.parent === service && method.methodKind === "unary", error);
    if (action === "list") {
      assert(method.name.startsWith("List") && body.pageToken === "page" &&
        reply.items?.[0] === value && reply.nextPageToken === "next", error);
      continue;
    }
    assert(method.name === verb + schema.name, error);
    if (action === "get" || action === "remove") {
      assert(body.id === id, error);
    } else {
      const field = method.input.fields.find((f) => f.name === model.Domain);
      assert(field?.message === schema && body[field.localName] === value, error);
      if (action === "update") assert.deepEqual(Array.from(body.updateMask?.paths ?? []), paths, error);
    }
  }
}
if (starter) await checkResource(starter);

function observeRoutes(cells) {
  const routes = [];
  for (const [entry, cell] of Object.entries(cells)) {
    let current = stages.get(cell.send);
    assert(current?.service === entry && current.slot.close === cell.close, "invalid cell " + entry);
    const route = { entry, stages: [] };
    for (;;) {
      const { service, options, next, slot } = current;
      assert(stages.delete(slot.send), "cycle or shared step at " + service);
      if (!next) {
        result.workers.push(observeWorker(service, options));
        break;
      }
      const step = stages.get(next.send);
      assert(!step || step.slot === next, "incorrect next stage at " + service);
      const output = step ? step.options.command : tails.get(next);
      assert(output?.kind === "message" && options.command?.kind === "message", "invalid schema at " + service);
      route.stages.push({
        service, input: options.command.typeName, output: output.typeName,
        parallelism: options.parallelism, capacity: options.capacity,
      });
      if (!step) {
        tails.delete(next);
        routes.push(route);
        break;
      }
      current = step;
    }
  }
  assert(!stages.size && !tails.size, "unreachable pipeline stage or output");
  return routes;
}

// A default message may satisfy every rule. Keep genuine validation errors
// and inject one negative result for valid inputs, so every method must
// propagate a validation failure before the first message reaches a handler.
let checkedInput, checkedWire, validations;
async function observeValidation() {
  const { createValidator } = await import("@bufbuild/protovalidate");
  expose("@bufbuild/protovalidate", {
    createValidator(options) {
      const validator = createValidator(options);
      return {
        validate(schema, message) {
          const outcome = validator.validate(schema, message);
          return outcome.kind === "valid"
            ? { kind: "invalid", error: { message: "probe validation fault", violations: [] } }
            : outcome;
        },
      };
    },
  });
  const { validate } = await load("server/gen/validation.js");
  expose("server/gen/validation.js", {
    validate(schema, message) {
      validations++;
      if (message.$typeName === schema.typeName) {
        checkedInput = schema;
        checkedWire = toBinary(schema, message);
      }
      return validate(schema, message);
    },
  });
}

// Exercise the adapter's actual universal handlers first. Then replay each
// registered method through a fresh policy per identity. Connect's in-process
// transport handles all four RPC shapes without a network or application code.
async function checkGates(router, token, createPolicy) {
  const transport = createRouterTransport((r) => r.handlers.push(...router.handlers));
  const clients = sdk.createClients(transport);
  result.access = [];
  async function* upload(message) { yield message; }
  const anonymous = [Code.Unauthenticated, "UNAUTHENTICATED", "anonymous request not rejected for "];
  const invalid = [Code.InvalidArgument, "VALIDATOR", "validation failure not enforced for "];
  const missingPermission = [Code.PermissionDenied, "PERMISSION_DENIED", "missing permission accepted for "];
  const missingRole = [Code.PermissionDenied, "ROLE_DENIED", "missing role accepted for "];
  // Do not let initial validator compilation race a short schema timeout.
  const tick = Date.now();
  context.Date = class extends Date { static now() { return tick; } };
  for (const { requestPath, method, service } of router.handlers) {
    const call = clients[service.typeName][method.localName];
    const rpc = operations.get(requestPath).endpoint;
    async function check(invoke, headers, [code, reason, diagnostic]) {
      validations = 0;
      checkedInput = undefined;
      const value = sample(method.input);
      const body = Buffer.from(toBinary(method.input, value));
      const input = rpc.clientStream ? upload(value) : value;
      let failure;
      try {
        const out = await invoke(input, { headers, timeoutMs: 5000 });
        if (rpc.serverStream) await out[Symbol.asyncIterator]().next();
      } catch (err) {
        if (!(err instanceof ConnectError)) throw err;
        failure = err;
      }
      assert(failure, diagnostic + requestPath);
      const outcome = { validations, code: failure.code, reason: failure.metadata.get("X-Error-Reason") };
      assert(outcome.code === code && outcome.reason === reason, diagnostic + requestPath);
      const required = code === Code.InvalidArgument ? method.input : undefined;
      assert(checkedInput === required && validations === (required ? 1 : 0),
        "incorrect validation order or count for " + requestPath);
      if (required) assert(body.equals(checkedWire), "Node changed binary request " + requestPath);
      return outcome;
    }
    if (!rpc.policy.public) {
      await check(call, {}, anonymous);
      await check(call, { Authorization: "Bearer wrong" },
        [Code.Unauthenticated, "UNAUTHENTICATED", "invalid bearer accepted for "]);
    }
    const headers = { "Idempotency-Key": "probe" };
    if (!rpc.policy.public) headers.Authorization = "Bearer " + token;
    await check(call, headers, invalid);

    async function trial(authenticated, grants, assigned, expected) {
      const options = { token, permissions: [...grants], roles: [...assigned], audit() {} };
      const request = { "Idempotency-Key": "probe" };
      if (authenticated) request.Authorization = "Bearer " + token;
      const identity = {
        authenticated: request.Authorization === "Bearer " + options.token,
        permissions: [...options.permissions], roles: [...options.roles],
      };
      const isolated = createRouterTransport(
        (r) => r.rpc(method, rpc.serverStream ? rejectUncheckedStream : rejectUnchecked),
        { router: createPolicy(options) },
      );
      const invoke = createClient(service, isolated)[method.localName];
      const outcome = await check(invoke, request, expected);
      result.access.push({ service: service.typeName, method: method.name, ...identity, ...outcome });
    }
    await trial(false, [], [], rpc.policy.public ? invalid : anonymous);
    if (rpc.policy.public) continue;
    const { permissions, roles } = rpc.policy;
    let foreign = "sf_probe_other";
    while (permissions.includes(foreign) || roles.includes(foreign) || roleTable.has(foreign)) foreign += "_";
    for (const missing of permissions) {
      const remaining = roles.filter(r => !roleTable.get(r)?.Permissions?.includes(missing));
      await trial(true, permissions.filter((p) => p !== missing), remaining, missingPermission);
      await trial(true, permissions.map((p) => p === missing ? foreign : p), remaining, missingPermission);
    }
    await trial(true, permissions, [], roles.length ? missingRole : invalid);
    if (roles.length) await trial(true, permissions, [foreign], missingRole);
    for (const role of roles) await trial(true, permissions, [role], invalid);
    for (const [name, g] of roleTable) {
      const permits = permissions.every(p => g.Permissions?.includes(p));
      const matches = !roles.length || roles.some(r => g.Roles.includes(r));
      await trial(true, [], [name], !permits ? missingPermission : !matches ? missingRole : invalid);
    }
  }
  delete context.Date;
}

// The app calls its compiled registry, policy factory and route binder,
// and the official Node adapter constructs the actual router.
async function observeApp() {
  const { connectNodeAdapter } = await import("@connectrpc/connect-node");
  const { openServices } = await load("server/gen/registry.js");
  await observeValidation();
  const { createPolicy } = await load("server/policy.js");
  const { contextValues } = await load("server/auth.js");
  let opened, policy, router, dispatch;
  expose("server/gen/registry.js", {
    async openServices(options) {
      assert(!opened, "duplicate registry");
      opened = await openServices(options);
      return opened;
    },
  });
  expose("server/policy.js", {
    createPolicy(options) {
      assert(!policy, "duplicate policy factory");
      policy = createPolicy(options);
      return policy;
    },
  });

  const registered = [];
  function observeAdapter(options) {
    checkBinary(options, "Node adapter");
    assert.equal(options.requestPathPrefix, "/rpc", "incorrect Connect prefix");
    assert(options.contextValues === contextValues, "missing auth context");
    assert(typeof policy?.requestGate === "function" && options.requestGate === policy.requestGate,
      "missing policy request gate");
    assert(policy.interceptors.length && policy.interceptors.every((fn) =>
      typeof fn === "function" && options.interceptors?.includes(fn)), "missing policy interceptor");
    assert(options.requireConnectProtocolHeader, "missing Connect protocol header check");
    const listener = connectNodeAdapter({
      ...options,
      routes(active) {
        assert(opened && !router, "invalid Connect router");
        router = active;
        const register = router.service;
        router.service = (desc, impl, opts) => {
          const name = desc.typeName;
          checkBinary(opts, name);
          const handler = handlers.get(impl);
          assert(handler?.service === name && desc === sdk.services[name] &&
            impl === opened.handlers[name], "invalid handler registration " + name);
          assert(handler.options.cells === opened.cells, "missing cell injection for " + name);
          // Connect otherwise registers an UNIMPLEMENTED fallback for a
          // removed method. Signature-compatible swaps also keep route names.
          for (const m of desc.methods) {
            assert(impl[m.localName] === handler.methods[m.localName],
              "missing or rebound handler /" + name + "/" + m.name);
          }
          registered.push(name);
          return register(desc, impl, opts);
        };
        options.routes(router);
      },
    });
    assert.equal(typeof listener, "function");
    // Stop at the adapter boundary, before request parsing and user code.
    return (req, res) => {
      assert(dispatch && !dispatch.called && req.url === dispatch.url &&
        req.method === "POST" && res === dispatch.response, "incorrect Connect dispatch " + dispatch?.url);
      dispatch.called = true;
    };
  }
  expose("@connectrpc/connect-node", { connectNodeAdapter: observeAdapter });
  expose("node:fs", { existsSync: () => existsSync("dist/index.html") });
  expose("node:fs/promises", { mkdir: () => assert.fail("unexpected filesystem write") });
  expose("node:path", { dirname });
  expose("sirv", { default: () => () => assert.fail("RPC sent to static assets") });

  const listeners = new Map();
  for (const protocol of ["node:http", "node:http2"]) {
    expose(protocol, {
      createServer(listener) {
        return Object.assign(new EventEmitter(), {
          listen(port, host, done) { listeners.set(protocol, listener); done(); },
          address() { return { port: 0 }; },
          close(done) { listeners.delete(protocol); done(); },
        });
      },
    });
  }
  const app = await load("server/app.js");
  const token = "probe";
  const server = await app.startServer({
    database: ":memory:", port: 0, http2Port: 0, token, audit() {},
    permissions: result.sdk.flatMap((e) => e.policy.permissions),
    roles: result.sdk.flatMap((e) => e.policy.roles),
  });
  try {
    assert(opened && router && server.cells === opened.cells, "missing Node services");
    const hosted = Object.keys(opened.handlers).sort();
    assert.equal(hosted.length, handlers.size, "unused handlers");
    assert.deepEqual(registered.sort(), hosted, "missing or duplicate registrations");
    result.hosted = registered;
    result.registered = router.handlers.map(({ requestPath, method }) => {
      const rpc = operations.get(requestPath);
      assert(rpc && rpc.method === method, "unexpected Connect route " + requestPath);
      return rpc.endpoint;
    });
    const paths = router.handlers.map((h) => h.requestPath);
    if (!paths.length) paths.push("/probe");
    for (const protocol of ["node:http", "node:http2"]) {
      for (const path of paths) {
        const url = "/rpc" + path;
        dispatch = { url, response: {}, called: false };
        await listeners.get(protocol)({ url, method: "POST" }, dispatch.response);
        assert(dispatch.called, "missing Connect dispatch for " + protocol + " " + url);
      }
    }
    result.workers = [];
    result.routes = observeRoutes(server.cells);
    await checkGates(router, token, createPolicy);
  } finally {
    await server.close();
  }
  assert(!listeners.size && !handlers.size, "server did not close");
}
if (node) await observeApp();
await checkDispatch();
if (node) await checkCache();
// Decode shadowed scalars with last-one-wins semantics. Merge our own ES
// serialization back through the official parser. Lists and unknown tags
// must now occur twice, even if the message type declares no fields.
const registry = createRegistry(...visited);
result.wire = Object.create(null);
for (const name of Object.keys(wire)) {
  const schema = registry.getMessage(name);
  assert(schema, "missing wire schema " + name);
  const value = sample(schema);
  if (value.$unknown?.length !== 1) {
    // Return the descriptors first: a changed field number is more specific
    // than the additional unknown tags that such a change produces.
    result.wireError = "expected a single unknown marker in " + name + ", got tags [" +
      (value.$unknown ?? []).map((field) => field.no).join(", ") + "]";
    break;
  }
  mergeFromBinary(schema, value, toBinary(schema, value));
  result.wire[name] = Buffer.from(toBinary(schema, value)).toString("base64");
}
process.stdout.write(JSON.stringify(result));
