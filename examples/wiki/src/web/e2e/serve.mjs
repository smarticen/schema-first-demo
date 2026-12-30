// Only a fresh local database. Never run registration, removal and test
// uploads against a developer's live workspace.
import { execFileSync, spawn } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { join, resolve } from "node:path";
import { tmpdir } from "node:os";
import { once } from "node:events";

const dir = mkdtempSync(join(tmpdir(), "wiki-e2e-"));
try {
  const db = join(dir, "test.db");
  execFileSync(
    "atlas",
    [
      "migrate",
      "apply",
      "--dir",
      "file://schema/sql/migrations",
      "--url",
      "sqlite://file:" + db + "?_fk=1",
    ],
    { stdio: "inherit" },
  );
  const child = spawn(resolve("bin/server"), ["-conf", resolve("out/wiki/configs")], {
    cwd: dir,
    env: {
      KRATOS_HTTP_ADDR: process.env.HTTP_ADDR,
      KRATOS_GRPC_ADDR: "127.0.0.1:0",
      KRATOS_HTTP_TIMEOUT: "90s",
      KRATOS_GRPC_TIMEOUT: "90s",
      WIKI_DEV_MAIL: "1",
      KRATOS_DATABASE_SOURCE: db,
      PATH: process.env.PATH,
      HOME: dir,
    },
    stdio: "inherit",
  });
  for (const signal of ["SIGINT", "SIGTERM"])
    process.once(signal, () => child.kill(signal));
  const [status, signal] = await once(child, "exit");
  if (status && !signal) process.exitCode = status;
} finally {
  rmSync(dir, { recursive: true, force: true });
}
