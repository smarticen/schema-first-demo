import { DatabaseSync } from "node:sqlite";
import { pathToFileURL } from "node:url";
import { catalog, checkColumn } from "./gen/resource_sql.js";
import { type Table, tables } from "./record.js";

// Running this module directly prints the final statements for a reviewed
// migration. It never opens a database or overwrites a previous signature.
if (process.argv[1] && pathToFileURL(process.argv[1]).href === import.meta.url) {
  console.log([catalog, ...tables.map(({ sql }) => sql.registration)].join("\n"));
}

function shape(db: DatabaseSync, name: string) {
  return db
    .prepare('SELECT name,type,"notnull",dflt_value,pk FROM pragma_table_info(?) ORDER BY name')
    .all(name);
}

function verify(db: DatabaseSync, reference: DatabaseSync, { resource, columns, sql }: Table) {
  const name = resource.table;
  const expected = shape(reference, name);
  const names = new Set(expected.map((column) => column.name));
  const required = ["id", "status", "created_at", "updated_at", ...columns.map((f) => f.column)];
  if (required.length !== names.size || required.some((column) => !names.has(column))) {
    throw new Error(`SQL and Protobuf fields disagree for ${name}. Review the migration and regenerate.`);
  }
  const actual = shape(db, name);
  if (actual.length && JSON.stringify(actual) !== JSON.stringify(expected)) {
    throw new Error(`SQLite schema mismatch for ${name}. Apply the reviewed migration before starting.`);
  }
  const previous = db
    .prepare("SELECT field_types FROM __sf_resource_types WHERE table_name = ?")
    .get(name)?.field_types;
  const fresh = !actual.length && previous === undefined;
  if (fresh) {
    db.exec(sql.schema);
    db.exec(sql.registration);
  } else if (!actual.length || previous !== sql.signature) {
    throw new Error(
      `Protobuf schema mismatch for ${name}. Stored types: ${previous ?? "missing"}. ` +
        `Expected: ${sql.signature}. See SQLite migrations in README.md before starting.`,
    );
  }
  const check = db.prepare(checkColumn);
  for (const field of columns) {
    const row = check.get(name, field.column, Number(field.index), Number(field.unique));
    if (!row?.valid) {
      throw new Error(`SQLite schema mismatch for ${name}.${field.column}. Review the column and indexes.`);
    }
  }
  if (!db.prepare(sql.uniqueCheck).get()?.valid) {
    throw new Error(`SQLite schema mismatch for ${name}. Review relationship uniqueness.`);
  }
  return fresh;
}

export function initialize(db: DatabaseSync) {
  const reference = new DatabaseSync(":memory:");
  let active = false;
  try {
    for (const { sql } of tables) reference.exec(sql.schema);
    // Serialize startup with other processes. Only a new source table may
    // install its constraints. Existing tables require an explicit migration.
    db.exec("BEGIN IMMEDIATE");
    active = true;
    db.exec(catalog);
    const fresh = new Set<Table>();
    for (const table of tables) {
      if (verify(db, reference, table)) fresh.add(table);
    }
    // A referenced table can follow its source, including optional cycles.
    const lookup = db.prepare("SELECT sql FROM sqlite_schema WHERE type='trigger' AND name=?");
    const counts = db.prepare(
      "SELECT count(*) AS total FROM sqlite_schema WHERE type='trigger' AND name GLOB ?",
    );
    for (const table of tables) {
      for (const trigger of table.sql.triggers) {
        if (fresh.has(table)) db.exec(trigger.sql);
        if (lookup.get(trigger.name)?.sql !== trigger.sql) {
          throw new Error(
            `SQLite schema mismatch for ${table.resource.table}. Review trigger ${trigger.name}.`,
          );
        }
      }
      if (counts.get(table.sql.triggerPattern)?.total !== table.sql.triggers.length) {
        throw new Error(
          `SQLite schema mismatch for ${table.resource.table}. Review obsolete reference triggers.`,
        );
      }
    }
    db.exec("COMMIT");
  } catch (error) {
    if (active) db.exec("ROLLBACK");
    throw error;
  } finally {
    reference.close();
  }
  db.exec("PRAGMA journal_mode = WAL");
}
