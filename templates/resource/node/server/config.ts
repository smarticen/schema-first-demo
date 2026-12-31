import { resources } from "../src/gen/resource.js";
import { hasRoleModel } from "../src/gen/sdk.js";
import { driver } from "./gen/resource_sql.js";

function databasePath() {
  if (driver) {
    const url = process.env.SF_DATABASE_URL || process.env.ATLAS_DATABASE_URL || "";
    return /^(?:postgres(?:ql)?|mysql):\/\//iu.test(url) ? url : "";
  }
  return process.env.SF_DATABASE || "../data/resources.db";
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
