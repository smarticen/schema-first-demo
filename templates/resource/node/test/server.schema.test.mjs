import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { test } from "node:test";
import { create } from "@bufbuild/protobuf";
import { Code, createContextValues } from "@connectrpc/connect";
import { tables } from "../.build/server/gen/resource_sql.js";
import { openResource } from "../.build/server/resource.js";
import { standalone as resource } from "./fixtures.mjs";

const { storage } = tables.get(resource.table);

// Each pair has the same SQLite column definition but different wire semantics.
const alternate = {
  int64: "uint64",
  uint64: "int64",
  bool: "int32",
  int32: "bool",
  uint32: "int32",
  timestamp: "string",
  string: "timestamp",
  float: "double",
  double: "float",
};

test("SQLite initializes atomically and rejects missing or conflicting type metadata", async (t) => {
  const dir = await mkdtemp(join(tmpdir(), "sf-types-"));
  t.after(() => rm(dir, { recursive: true, force: true }));
  const database = join(dir, "records.db");
  const ctx = { signal: new AbortController().signal, values: createContextValues() };
  async function withStore(operation) {
    const store = await openResource(`sqlite:${database}`, resource.schema);
    try {
      return await operation(store);
    } finally {
      await store.close();
    }
  }

  const attempts = await Promise.allSettled(
    Array.from({ length: 3 }, () => withStore((store) => store.create(ctx, create(resource.schema)))),
  );
  const records = [];
  for (const attempt of attempts) {
    if (attempt.status === "fulfilled") records.push(attempt.value);
    else assert.equal(attempt.reason.code, Code.InvalidArgument);
  }
  const unique = [...storage.values()].some((f) => f.unique);
  assert.equal(records.length, unique ? 1 : 3);
  const reopen = () => withStore((store) => store.get(ctx, records[0].id));
  const db = new DatabaseSync(database);
  try {
    const read = () =>
      db.prepare("SELECT field_types FROM __sf_resource_types WHERE table_name = ?").get(resource.table)
        .field_types;
    const expected = read();
    const field = resource.fields[0];
    const previous = expected.replace(
      `"${field.name}:${field.kind}`,
      `"${field.name}:${alternate[field.kind]}`,
    );
    assert.notEqual(previous, expected);
    db.prepare("UPDATE __sf_resource_types SET field_types = ? WHERE table_name = ?").run(
      previous,
      resource.table,
    );
    await assert.rejects(reopen(), /Protobuf schema mismatch/);
    assert.equal(read(), previous);

    db.exec("ALTER TABLE __sf_resource_types RENAME TO saved_types");
    await assert.rejects(reopen(), /Stored types: missing/);
    const sql = execFileSync(process.execPath, [".build/server/schema.js"], { encoding: "utf8" });
    assert.equal(
      db.prepare("SELECT 1 FROM sqlite_schema WHERE name = '__sf_resource_types'").get(),
      undefined,
    );
    db.exec("ALTER TABLE saved_types RENAME TO __sf_resource_types");
    assert.throws(() => db.exec(sql), /UNIQUE constraint/);
    assert.equal(read(), previous);
    const restored = db
      .prepare("UPDATE __sf_resource_types SET field_types = ? WHERE table_name = ? AND field_types = ?")
      .run(expected, resource.table, previous);
    assert.equal(restored.changes, 1);
    assert.equal(read(), expected);
    assert.deepEqual(await reopen(), records[0]);
    const uniqueIndex = [...tables.values()].flatMap(({ uniqueIndexes }) => uniqueIndexes)[0];
    if (uniqueIndex) {
      db.exec(`DROP INDEX "${uniqueIndex.name}"`);
      await assert.rejects(reopen(), /schema mismatch.*uniqueness/);
      db.exec(uniqueIndex.sql.replace("status = 1", "status = 2"));
      await assert.rejects(reopen(), /schema mismatch.*uniqueness/);
      db.exec(`DROP INDEX "${uniqueIndex.name}"`);
      db.exec(uniqueIndex.sql);
      assert.deepEqual(await reopen(), records[0]);
    }
    // Only schema initialization may install a new source's triggers.
    // A changed, missing or obsolete constraint must abort the entire startup.
    const trigger = [...tables.values()].flatMap(({ triggers }) => triggers)[0];
    if (trigger) {
      db.exec(`DROP TRIGGER "${trigger.name}"`);
      await assert.rejects(reopen(), /schema mismatch.*trigger/);
      db.exec(trigger.sql.replace("sf_reference_missing", "modified"));
      await assert.rejects(reopen(), /schema mismatch.*trigger/);
      db.exec(`DROP TRIGGER "${trigger.name}"`);
      db.exec(trigger.sql);
    }
    db.exec(
      `CREATE TRIGGER "sf_ref_${resource.table}__old__update" AFTER UPDATE ON "${resource.table}" BEGIN SELECT 1; END`,
    );
    await assert.rejects(reopen(), /obsolete reference triggers/);
    db.exec(`DROP TRIGGER "sf_ref_${resource.table}__old__update"`);
    assert.deepEqual(await reopen(), records[0]);
    const indexed = [...storage.values()].find((f) => f.index && !f.unique);
    if (indexed) {
      const index = db
        .prepare(
          "SELECT i.name FROM pragma_index_list(?) i JOIN pragma_index_info(i.name) k WHERE k.name = ?",
        )
        .get(resource.table, indexed.column);
      db.exec(`DROP INDEX "${index.name}"`);
      await assert.rejects(reopen(), /schema mismatch/);
      assert.equal(db.prepare("SELECT 1 FROM sqlite_schema WHERE name = ?").get(index.name), undefined);
    }
  } finally {
    db.close();
  }
});
