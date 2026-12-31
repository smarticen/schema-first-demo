// Read-only snapshot after a Wiki build. See generation-study.md.
import assert from "node:assert/strict";
import { globSync, readFileSync } from "node:fs";
import { createFileRegistry, fromBinary } from "@bufbuild/protobuf";
import { FileDescriptorSetSchema, MethodOptions_IdempotencyLevel } from "@bufbuild/protobuf/wkt";
import { format } from "prettier";

const cache = new Map();
function read(file) {
  if (!cache.has(file)) cache.set(file, readFileSync(file, "utf8"));
  return cache.get(file);
}
const { name, rpcs, capabilities } = JSON.parse(read(0));
assert.equal(name, "wiki");
// The public web SDK omits internal services. Inspect the full source descriptors.
const bytes = readFileSync(process.argv[2]);
const descriptors = createFileRegistry(fromBinary(FileDescriptorSetSchema, bytes));
const methods = new Map();
for (const file of descriptors.files)
  for (const service of file.services)
    for (const method of service.methods)
      methods.set("/" + service.typeName + "/" + method.name, method);
const has = (r, feature) => capabilities.some((c) => c.subject === r.rpc && c.feature === feature);
const queries = rpcs.filter((r) => has(r, "query"));
const commands = rpcs.filter((r) => has(r, "command"));
const custom = (r) => r.handler === "application" && !r.transaction_wrapped;
const shape = (list) => ({
  total: list.length,
  crud: list.filter((r) => r.handler === "crud").length,
  transaction: list.filter((r) => r.transaction_wrapped).length,
  remaining: list.filter(custom).length,
});
for (const r of rpcs) {
  assert.equal(methods.get(r.rpc)?.output.typeName, r.output);
  assert.equal(methods.get(r.rpc)?.input.typeName, r.input);
}

// In these gofmt files top-level functions end on a line starting with } or
// are one-liners. Fail if a name is ambiguous, missing or counted twice.
const count = (s) => s.split(/\r?\n/).filter((line) => line.trim()).length;
const used = new Set();
const rows = [];
function take(area, file, symbol, begin, end) {
  const lines = read(file).split(/\r?\n/);
  assert(begin >= 1 && begin <= end && end <= lines.length);
  for (let n = begin; n <= end; n++) {
    const key = file + ":" + n;
    assert(!used.has(key), key);
    used.add(key);
  }
  const size = count(lines.slice(begin - 1, end).join("\n"));
  rows.push({ area, file, symbol, begin, end, size });
  return size;
}
function select(area, dir, names) {
  const files = globSync("src/internal/" + dir + ".go").filter((p) => !p.endsWith("_test.go"));
  for (const name of names.split(" ")) {
    const pattern = new RegExp("^func (?:\\([^)]+\\) )?" + name + "\\(");
    const before = rows.length;
    for (const file of files) {
      const lines = read(file).split(/\r?\n/);
      lines.forEach((line, i) => {
        if (!pattern.test(line)) return;
        const end = line.endsWith("}") ? i : lines.indexOf("}", i + 1);
        take(area, file, name, i + 1, end + 1);
      });
    }
    assert.equal(rows.length, before + 1, dir + "/" + name);
  }
}
const join = [];
for (const r of queries.filter(custom)) {
  const { name, output } = methods.get(r.rpc);
  if (output.fields.length && output.fields.every((f) => f.fieldKind === "message" && !f.oneof))
    join.push([name, output.fields.length]);
  select("query", "biz/*", name);
}

// Two alternative invitation entry points. Count the actual replaced spans
// and the entire formatted host glue, including imports and local callbacks.
const forms = {};
const form = 'const Accept = commandForms["/space.v1.SpaceService/AcceptInvitation"];';
const controls = 'import { commandForms } from "@gen/pages/controls";';
const sdk = 'import { accountAccess, transport } from "../data/api";';
async function scenario(page, spans, imports, jsx) {
  const file = "src/web/src/features/" + page + ".tsx";
  const lines = read(file).split(/\r?\n/);
  let old = 0;
  for (const [begin, end, check] of spans) {
    assert(lines[begin - 1].includes(check), page + ":" + begin);
    old += take("form", file, check, begin, end);
  }
  const options = { parser: "typescript", filepath: page + ".tsx" };
  const header = await format([controls, imports, form].join("\n"), options);
  const fragment = await format("<>\n" + jsx + "\n</>", options);
  const pretty = header + fragment.trim().split("\n").slice(1, -1).join("\n");
  const added = count(pretty);
  forms[page] = { old, added, netRemoved: old - added, pretty };
}
await scenario("Accounts", [[22,22,"acceptInvitation"],[29,29,"sessionChangeKey"],[181,186,"const accept"],[192,197,"accept.error"]],
  'import { accountAccess, sessionChangeKey, transport } from "../data/api";',
  `{logout.error?.rawMessage}
  <Accept fields={[]} fixed={{ token: params.get("invite") ?? "" }} principal={accountAccess(user)}
    transport={transport} invalidate={() => {}} submitLabel="接受邀请"
    onSuccess={({ spaceId }) => { localStorage.setItem("spaceWikiID", spaceId); location.assign("/"); }} />`);
await scenario("Home", [[3,3,"useMutation"],[10,10,"Check"],[23,26,"import"],[132,145,"const accept"],[202,206,"ui.outline"]],
  [sdk, 'import { useQuery } from "@connectrpc/connect-query";',
    'import { mySpaces } from "@gen/space/v1/space-SpaceService_connectquery";'].join("\n"),
  `<Accept fields={[]} fixed={{ invitationId: inv.id }} principal={accountAccess(user)}
    transport={transport} invalidate={() => {}} submitLabel="接受" onSuccess={({ spaceId }) => open(spaceId)} />`);

// Future packages. Inventory only, including policy inside the selected
// functions. No credit for existing dependencies, tests, or generated files.
select("identity", "biz/accounts", "verifier Login start Session Logout Change");
select("identity", "biz/state_accounts", "Credentials StartSession Session EndSession ReplaceSecret resetSessions");
select("identity", "biz/mail", "SendReset ResetSecret smtpClient sendSMTP postLetter");
select("identity", "biz/state_mail", "IssueAction FinishAction");
select("document", "ingest/office_tools", "runParser withParserDir parserTimeout legacyOffice convertOffice readLimitedFile pdfDocument imagePages pdfFigures");
select("document", "ingest/pdf_ocr", "recognize renderPDF readScan wordConfidence");
select("document", "ingest/pdf_layout", "nativeLayer exclude");
select("document", "ingest/office", "openOffice open read links scan flush token start reference paragraphs embed office word slideOrder slide");
select("document", "ingest/tables", "csvRows row spreadsheet sheetRows sheetMedia");
select("document", "ingest/sheet_metadata", "sheetDetails display");
select("document", "ingest/preview", "Preview previewImage previewSlides");
select("collaboration", "realtime/handler", "New authorize ServeHTTP Hijack WriteHeader admitted beforeSend watch load save Notify resetReplica");
select("collaboration", "document/document", "New Apply Checkpoint Snapshot Matches Contains");

for (const [module, names] of [
  ["drafts", "outstanding mayDiscard localDraft mayResume mergeDraft remaining Drafts"],
  ["collaboration", "remoteCarets roster observedSnapshot position patchText"],
]) {
  const file = "src/web/src/data/" + module + ".ts";
  const lines = read(file).split(/\r?\n/);
  for (const symbol of names.split(" ")) {
    const start = lines.findIndex((line) => line.startsWith("export function " + symbol + "(") ||
      line.startsWith("function " + symbol + "(") || line.startsWith("export class " + symbol + " "));
    take("client", file, symbol, start + 1, lines.indexOf("}", start + 1) + 1);
  }
}

const totals = {};
for (const { area, size } of rows) totals[area] = (totals[area] ?? 0) + size;
const noSideEffects = [...methods].filter(([, m]) =>
  m.proto.options?.idempotencyLevel === MethodOptions_IdempotencyLevel.NO_SIDE_EFFECTS).map(([rpc]) => rpc);
console.log(JSON.stringify({ public: shape(rpcs), queries: shape(queries), commands: shape(commands),
  descriptors: methods.size, formsAvailable: commands.filter((r) => has(r, "command-form")).length, noSideEffects, join, forms, totals, rows }, null, 2));
