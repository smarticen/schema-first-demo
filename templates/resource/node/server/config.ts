import { existsSync } from "node:fs";
import { resource, resources } from "../src/gen/resource.js";
import { driver } from "./gen/resource_sql.js";

function databasePath() {
  if (driver) {
    const url = process.env.SF_DATABASE_URL || process.env.ATLAS_DATABASE_URL || "";
    return /^(?:postgres(?:ql)?|mysql):\/\//iu.test(url) ? url : "";
  }
  if (process.env.SF_DATABASE) return process.env.SF_DATABASE;
  // Adding a resource must not silently replace an existing single-resource database.
  const shared = "../data/resources.db";
  const candidates = new Set([shared, ...resources.map((r) => `../data/${r.name}.db`)]);
  const existing = [...candidates].filter(existsSync);
  if (existing.length > 1) throw new Error("Several resource databases found. Set SF_DATABASE explicitly.");
  return existing[0] ?? (resources.length > 1 ? shared : `../data/${resource.name}.db`);
}

const credentials = new Map(
  resources.map((r) => [r.service.typeName, [`${r.name}:read`, `${r.name}:write`]]),
);

export const config = {
  database: databasePath(),
  credentialService: credentials,
  token: process.env.SF_API_TOKEN,
  local: process.env.SF_DEV_LOCAL === "1",
  permissions: [...credentials.values()].flat(),
};
