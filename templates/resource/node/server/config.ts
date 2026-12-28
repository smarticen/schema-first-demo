import { existsSync } from "node:fs";
import { resource, resources } from "../src/gen/resource.js";
import { hasRoleModel } from "../src/gen/sdk.js";
import { driver, tables } from "./gen/resource_sql.js";

function databasePath() {
  if (driver) {
    const url = process.env.SF_DATABASE_URL || process.env.ATLAS_DATABASE_URL || "";
    return /^(?:postgres(?:ql)?|mysql):\/\//iu.test(url) ? url : "";
  }
  if (process.env.SF_DATABASE) return process.env.SF_DATABASE;
  // Honor both the original single-resource filename and an existing file
  // created with the current name. Never choose between two populated paths.
  const shared = "../data/resources.db";
  const stableFile = (r: typeof resource) => `../data/${tables.get(r.table)?.databaseName ?? r.name}.db`;
  const candidates = new Set([shared, ...resources.flatMap((r) => [stableFile(r), `../data/${r.name}.db`])]);
  const existing = [...candidates].filter(existsSync);
  if (existing.length > 1) throw new Error("Several resource databases found. Set SF_DATABASE explicitly.");
  return existing[0] ?? (resources.length > 1 ? shared : stableFile(resource));
}

const credentials = new Map(
  resources.map((r) => [r.service.typeName, [`${r.name}:read`, `${r.name}:write`]]),
);

// A declared role model needs an explicit binding. Never fall back to all
// CRUD permissions for an unbound identity or an unknown role.
const roles = process.env.SF_API_ROLES?.split(",")
  .map((role) => role.trim())
  .filter(Boolean);

export const config = {
  database: databasePath(),
  credentialService: credentials,
  token: process.env.SF_API_TOKEN,
  local: process.env.SF_DEV_LOCAL === "1",
  roles: roles ?? [],
  permissions: hasRoleModel || process.env.SF_API_ROLES ? [] : [...credentials.values()].flat(),
};
