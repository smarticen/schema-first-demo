import assert from "node:assert/strict";
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";

// Leave the positive fixture intact. Copy all unchanged inputs byte-for-byte.
const files = [
  "descriptor.binpb", "reference.binpb", "entries.json", "go.json", "go-runtime.txt",
  "client.json", "client-wire.json", "node.json", "node-wire.json",
];
const original = Object.fromEntries(files.map((file) => [file, readFileSync(file)]));
const cases = ".lake/rejections";
mkdirSync(cases);
function reject(name, expected, changes) {
  const dir = join(cases, name);
  mkdirSync(dir);
  for (const [file, data] of Object.entries({ ...original, ...changes })) {
    if (data !== null) writeFileSync(join(dir, file), data);
  }
  writeFileSync(join(dir, "expected.txt"), expected);
}
function json(file, edit) {
  const report = JSON.parse(original[file]);
  edit(report);
  return { [file]: JSON.stringify(report) };
}

const service = "stock_item.v1.StockItemService";
const create = `/${service}/CreateStockItem`;
const get = `/${service}/GetStockItem`;
const stock = "stock_item/v1/stock_item.proto";
const frames = "frames/v1/frames.proto";

// Preserve valid Protobuf lengths while changing the actual service declaration.
function rename(bytes) {
  const copy = Buffer.from(bytes);
  const pos = copy.indexOf("StockItemService");
  assert.notEqual(pos, -1);
  copy[pos] = "X".charCodeAt(0);
  return copy;
}
reject("missing-report", "missing file node.json", { "node.json": null });
reject("swapped-reports", "unexpected field access", {
  "client.json": original["node.json"], "node.json": original["client.json"],
});
reject("source", "binary evidence mismatch: original FileDescriptorSet differs from rawInput",
  { "descriptor.binpb": rename(original["descriptor.binpb"]) });
reject("roots", "FileToGenerate scope differs", json("entries.json", (roots) => roots.pop()));
reject("missing-file", `binary evidence mismatch: missing reflected file ${frames}`,
  json("node.json", (r) => { delete r.files[frames]; }));
reject("swapped-files", `binary evidence mismatch: descriptor key ${frames}`,
  json("client.json", (r) => { [r.files[frames], r.files[stock]] = [r.files[stock], r.files[frames]]; }));
reject("reflected-service", `binary evidence mismatch: service/method or option bytes in ${stock}`,
  json("node.json", (r) => { r.files[stock] = rename(Buffer.from(r.files[stock], "base64")).toString("base64"); }));

reject("go-registration", "Go observation mismatch: gRPC cardinality",
  json("go.json", (r) => { delete r.GRPC[service]; }));
reject("go-stream", `Go observation mismatch: gRPC method ${create}`,
  json("go.json", (r) => { r.GRPC[service].Methods.find((m) => m.Name === "CreateStockItem").IsServerStream = true; }));
reject("go-dispatch", `Go observation mismatch: dispatch ${create}`,
  json("go.json", (r) => { r.Dispatch[create].Handler = r.Dispatch[get].Handler; }));
reject("go-timeout-ns", `Go observation mismatch: policy ${create}`,
  json("go.json", (r) => { Object.values(r.Policies)[0][create].Timeout++; }));
reject("go-ttl-ns", `Go observation mismatch: policy ${get}`,
  json("go.json", (r) => { Object.values(r.Policies)[0][get].CacheTTL++; }));
reject("go-error", "Go observation mismatch: error helper or response stock_item.v1.ErrorReason.STOCK_ITEM_NOT_FOUND",
  json("go.json", (r) => { r.Errors.find((e) => e.Name === "STOCK_ITEM_NOT_FOUND").Response.Code++; }));

for (const side of ["client", "node"]) {
  const file = side + ".json";
  reject(side + "-method", "sdk[0] differs from certificate",
    json(file, (r) => { r.sdk[0].method = "CreateOther"; }));
  reject(side + "-stream", "browser[0] differs from certificate",
    json(file, (r) => { r.browser[0].serverStream = true; }));
}
reject("browser-order", "browser in SDK order[0] differs from certificate",
  json("client.json", (r) => r.browser.reverse()));
reject("node-registration", "registered[0] differs from certificate",
  json("node.json", (r) => { r.registered[0].clientStream = true; }));
reject("client-error", "responses[0] differs from certificate",
  json("client.json", (r) => { r.responses[0].code++; }));
reject("node-error", "faults[0] differs from certificate",
  json("node.json", (r) => { r.faults[0].status++; }));
reject("pipeline-entry", "routes[0] wrong pipeline entry",
  json("node.json", (r) => { r.routes[0].entry = r.routes[0].stages[1].service; }));
reject("pipeline-capacity", "routes[0] differs from certificate",
  json("node.json", (r) => { r.routes[0].stages[1].capacity--; }));
reject("pipeline-order", "routes[0] differs from certificate",
  json("node.json", (r) => { const s = r.routes[0].stages; [s[1], s[2]] = [s[2], s[1]]; }));

// Mutate one wire observation at a time without touching method declarations.
const batch = "frames.v1.FramesBatchRef";
const empty = "google.protobuf.Empty";
const mask = "google.protobuf.FieldMask";
function wire(side, type, edit) {
  return json(side + ".json", (r) => {
    r.wire[type] = edit(Buffer.from(r.wire[type], "base64")).toString("base64");
  });
}
reject("missing-challenge", "missing file node-wire.json", { "node-wire.json": null });
reject("missing-dto", "wire challenge types differ from schema",
  json("client-wire.json", (r) => { delete r[batch]; }));
reject("wire-echo", `wire ${empty}: unchanged challenge`,
  json("client.json", (r) => { r.wire[empty] = JSON.parse(original["client-wire.json"])[empty]; }));
reject("wire-unknown", `wire ${batch}: unknown field mismatch`,
  wire("node", batch, (b) => b.subarray(0, -7)));
reject("wire-duplicate", `wire ${batch}.slot: field mismatch`,
  wire("client", batch, (b) => Buffer.concat([Buffer.from([8, 0]), b])));
reject("wire-scalar", `wire ${batch}.slot: field mismatch`,
  wire("node", batch, (b) => { assert.equal(b[0], 8); b[1] ^= 1; return b; }));
reject("wire-list", `wire ${mask}.paths: field mismatch`,
  wire("client", mask, (b) => b.subarray(4)));

// Reflection drives the type observations, the actual generated constructor
// drives the queue, service and callback sequence observations.
const goRuntime = "go-runtime.txt";
const constructorName = "NewFramesDecodeLocalPipeline";
function generatedLine(old, replacement) {
  const code = original[goRuntime].toString();
  assert.equal(code.split(old).length, 2);
  return { [goRuntime]: code.replace(old, replacement) };
}
reject("go-missing-rest", "missing Go HTTP route GET /v1/stock_items/list",
  json("go.json", (r) => { r.HTTP = r.HTTP.filter((row) => row.Path !== "/v1/stock_items/list"); }));
reject("go-mux-pattern", "changed Go HTTP route GET /v1/stock_items/{id}",
  json("go.json", (r) => { r.HTTP.find((row) => row.Path.endsWith("/{id}") && row.Method === "GET").Pattern += "$"; }));
reject("go-missing-ctor", "missing Go constructor " + constructorName,
  json("go.json", (r) => { delete r.Constructors[constructorName]; }));
reject("go-output-type", "Go constructor mismatch: signature frames.v1.FramesGrayService",
  json("go.json", (r) => { r.Constructors[constructorName][1].output = "stock_item.v1.StockItem"; }));
reject("go-entry-capacity", "Go constructor mismatch: entry capacity frames.v1.FramesDecodeService",
  generatedLine("p := newLocalPipeline(32,", "p := newLocalPipeline(33,"));
reject("go-intermediate-capacity", "Go constructor mismatch: callback frames.v1.FramesDecodeService",
  generatedLine("pipelineNext(link0, 2, 32,", "pipelineNext(link0, 2, 31,"));
reject("go-equal-type-wrong-step", "Go constructor mismatch: callback frames.v1.FramesGrayService",
  generatedLine('"frames.v1.FramesGrayService", step1', '"frames.v1.FramesGrayService", step2'));
reject("go-worker-count", "Go constructor mismatch: callback frames.v1.FramesCollectService",
  generatedLine("link2.finish(1,", "link2.finish(2,"));

// The imported HTTP type is intentionally outside the sparse DTO closure.
// Keep its extension, method bytes and wire types intact. A name-only or
// number-only ABI comparison would accept this GET/PUT permutation.
const changedSchema = Buffer.from(original["descriptor.binpb"]);
for (const [key, value] of [["get", 3], ["put", 2]]) {
  const field = Buffer.from("\x0a\x03" + key + "\x18");
  const pos = changedSchema.indexOf(field);
  assert.notEqual(pos, -1);
  assert.equal(pos, changedSchema.lastIndexOf(field));
  changedSchema[pos + field.length] = value;
}
reject("http-option-schema", "Protobuf option mismatch: field google.api.HttpRule.get at tag 3",
  { "descriptor.binpb": changedSchema });
const changedReference = Buffer.from(original["reference.binpb"]);
const httpSlot = Buffer.from("\x0a\x04http\x12\x1e.google.protobuf.MethodOptions");
const optionPos = changedReference.indexOf(httpSlot);
assert.notEqual(optionPos, -1);
changedReference[optionPos + 2] = "x".charCodeAt(0);
reject("wrong-reference-slot", "Protobuf option mismatch: extension google.api.xttp on .google.protobuf.MethodOptions at tag 72295728",
  { "reference.binpb": changedReference });
