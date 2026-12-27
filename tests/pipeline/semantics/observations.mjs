// Convert numeric observations only. A log cannot inject Lean terms or supply
// the expected request list. Preserve arrival order, including duplicates.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

const outcomes = new Set(["ok", "failed", "invalid", "cancelled", "rejected"]);

function u32(n) {
  assert(Number.isInteger(n) && n >= 0 && n <= 0xffff_ffff);
  return n;
}

function event(fields) {
  assert(Array.isArray(fields));
  const [kind, id, detail, value] = fields;
  assert.equal(fields.length, kind === "fail" ? 3 : 4);
  switch (kind) {
    case "enter": return `.enter ${u32(id)} ${u32(detail)} ${u32(value)}`;
    case "fail": return `.fail ${u32(id)} ${u32(detail)}`;
    case "reply":
      assert(outcomes.has(detail));
      return `.reply ${u32(id)} .${detail} ${u32(value)}`;
    default: assert.fail("unknown event");
  }
}

function mailbox(fields) {
  assert(Array.isArray(fields) && fields.length === 3);
  const [code, credits, journal] = fields;
  assert(u32(code) <= 5);
  assert(Array.isArray(journal));
  if (code !== 0) assert(credits === 0 && journal.length === 0);
  return `(${code},${u32(credits)},[${journal.map(u32).join(",")}])`;
}

function emit(name, path, type, format) {
  const rows = JSON.parse(readFileSync(path, "utf8"));
  assert(Array.isArray(rows) && rows.length > 0);
  console.log(`def ${name} : List ${type} := [\n  ${rows.map(format).join(",\n  ")}\n]`);
  console.error(`${name}: ${rows.length} observed events`);
}

console.log("import Application\nopen SfCore Application\nnamespace Observed");
for (const [lang, path] of [["go", process.argv[2]], ["ts", process.argv[3]]]) {
  emit(lang + "Log", path, "Trace.Event", event);
  for (const service of ["Vault", "Zone"]) {
    emit(lang + service, path + "." + service, "(Nat × Nat × List Nat)", mailbox);
  }
}
