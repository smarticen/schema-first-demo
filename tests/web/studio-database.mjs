import assert from "node:assert/strict";
import { execFile } from "node:child_process";
import { mkdtemp, readFile, readdir, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { promisify } from "node:util";
import { checkApps } from "./app.mjs";

const run = promisify(execFile);
const sf = process.env.SF_BIN ? resolve(process.env.SF_BIN) : "sf";

// Each target uses an empty, disposable database. Never use a developer's
// connection settings, including those inherited from the test process.
export async function checkStudioDatabase(db, starter, checkStudio, request) {
  assert.ok(["mysql", "postgres"].includes(db));
  assert.equal(process.argv.length, 3, "select one backend, e.g. npm run studio -- fullstack");
  const postgres = db === "postgres";
  const port = postgres ? "5432" : "3306";
  const password = crypto.randomUUID();
  const out = await mkdtemp(join(tmpdir(), "sf-studio-db-"));
  const dir = join(out, "internal/data/sql/migrations");
  const versions = async () => (await readdir(dir)).filter((name) => name.endsWith(".sql")).sort();
  const { stdout } = await run("docker", [
    "run", "--rm", "-d", "-p", "127.0.0.1::" + port,
    "-e", (postgres ? "POSTGRES" : "MYSQL_ROOT") + "_PASSWORD=" + password,
    "-e", postgres ? "POSTGRES_DB=studio" : "MYSQL_DATABASE=studio",
    postgres ? "postgres:17" : "mysql:8.4",
  ]);
  const container = stdout.trim();
  try {
    const host = (await run("docker", ["port", container, port])).stdout.trim();
    const url = postgres ? `postgres://postgres:${password}@${host}/studio?sslmode=disable` : `mysql://root:${password}@${host}/studio`;
    const databaseEnv = {
      ATLAS_DATABASE_URL: url,
      SF_DATABASE_URL: postgres ? url : url + "?allowPublicKeyRetrieval=true",
      KRATOS_DATABASE_SOURCE: postgres ? url : `root:${password}@tcp(${host})/studio?parseTime=true&charset=utf8mb4`,
    };
    const options = { ...starter, db, out, databaseEnv };
    let task, member;
    await checkApps(async (app) => {
      await checkStudio(app);
      const customer = await request(app, "Customer", "CreateCustomer", { customer: { name: "云山设计" } });
      const project = await request(app, "Project", "CreateProject", { project: { title: "手册", customerId: customer.id } });
      member = await request(app, "Member", "CreateMember", { member: { name: "秦夕", email: "qin@example.com" } });
      task = await request(app, "Task", "CreateTask", { task: { title: "定稿", projectId: project.id, hours: 7 } });
    }, options);

    const before = await versions();
    assert.equal(before.length, 1);
    const initial = await readFile(join(dir, before[0]));
    const oldChecksum = await readFile(join(dir, "atlas.sum"));
    const prepare = async (root) => {
      const path = join(root, "proto/model/studio/v1/studio.proto");
      const proto = await readFile(path, "utf8");
      await writeFile(path, proto.replace(/}\s*$/, `  string notes = 6;
  string reviewer_id = 7 [
    (google.api.resource_reference).type = "studio.example.com/Member",
    (sf.arch.v2.field_contract).meta = { key: "label" value: "审核人" }
  ];
}
`));
      const plan = await run(sf, ["migrate", "diff", "-d", out, "--source", root, "--dry-run"]);
      assert.match(plan.stdout, /reviewer_id/);
      assert.deepEqual(await versions(), before);
      assert.deepEqual(await readFile(join(dir, "atlas.sum")), oldChecksum);
    };
    await checkApps(async (app) => {
      const get = () => request(app, "Task", "GetTask", { id: task.id });
      const value = await get();
      assert.equal(value.title, task.title);
      assert.equal(value.hours, 7);
      assert.equal(value.projectId, task.projectId);
      assert.equal(value.reviewerId ?? "", "");
      const update = (reviewerId) => ({
        task: { id: task.id, reviewerId, notes: "编辑校对" }, updateMask: "reviewerId,notes",
      });
      await request(app, "Task", "UpdateTask", update(crypto.randomUUID()), 400, "REFERENCE_MISSING");
      assert.deepEqual(await get(), value);
      await request(app, "Task", "UpdateTask", update(member.id));
      await request(app, "Member", "DeleteMember", { id: member.id }, 409, "REFERENCE_IN_USE");
      const saved = await get();
      assert.equal(saved.reviewerId, member.id);
      assert.equal(saved.notes, "编辑校对");
      assert.equal(saved.hours, 7);
    }, { ...options, prepare, fresh: false });
    const after = await versions();
    assert.equal(after.length, 2);
    assert.deepEqual(await readFile(join(dir, before[0])), initial);
    const sql = await readFile(join(dir, after[1]), "utf8");
    for (const pattern of [/ALTER TABLE/i, /reviewer_id/, /notes/, /FOREIGN KEY/i]) assert.match(sql, pattern);
    const sum = await readFile(join(dir, "atlas.sum"));
    await run(sf, ["generate", "-d", out]);
    assert.deepEqual(await versions(), after);
    assert.deepEqual(await readFile(join(dir, "atlas.sum")), sum);
    const model = join(out, "proto/model/studio/v1/studio.proto");
    await writeFile(model, (await readFile(model, "utf8")).replace("int32 hours", "int64 hours").replace(".int32.gte", ".int64.gte"));
    await assert.rejects(run(sf, ["generate", "-d", out]), /type change of tasks.hours/);
    assert.deepEqual(await versions(), after);
    assert.deepEqual(await readFile(join(dir, "atlas.sum")), sum);
    console.log(`[${db}] Studio migration preserved rows and history, new columns and FK verified, regeneration clean`);
  } finally {
    await run("docker", ["rm", "-f", container]);
    await rm(out, { recursive: true, force: true, maxRetries: 3 });
  }
}
