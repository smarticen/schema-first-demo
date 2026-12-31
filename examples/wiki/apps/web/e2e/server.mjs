import { execFileSync } from "node:child_process";
import { resolve } from "node:path";

function atlasFileURL(path) {
  const posix = resolve(path).replaceAll("\\", "/");
  return (
    "file://" +
    posix
      .split("/")
      .map((seg, i) =>
        i === 0 && /^[A-Za-z]:$/.test(seg) ? seg : encodeURIComponent(seg),
      )
      .join("/")
  );
}

export const server = resolve(
  process.platform === "win32" ? "../../bin/server.exe" : "../../bin/server",
);

export function migrate(dir) {
  execFileSync(
    "atlas",
    [
      "migrate",
      "apply",
      "--dir",
      atlasFileURL("../api/schema/sql/sqlite/migrations"),
      "--url",
      "sqlite://test.db?_fk=1",
    ],
    { cwd: dir, stdio: "inherit" },
  );
}
