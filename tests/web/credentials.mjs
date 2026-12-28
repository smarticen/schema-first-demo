import assert from "node:assert/strict";
import { Code } from "@connectrpc/connect";
import { startServer } from "./.build/server/app.js";
import { can, createBrowserClients, hasRoleModel, mayAccess, permissionsForRoles, resolvePrincipal, services } from "./.build/src/gen/sdk.js";
assert.equal(hasRoleModel, true);
process.env.SF_API_TOKEN = "probe";
process.env.SF_API_ROLES = "unknown, record-user";
process.env.SF_DEV_LOCAL = "1";
const { config } = await import("./.build/server/config.js");
const app = await startServer({ ...config, port: 0, database: ":memory:", audit() {} });
try {
  const clients = createBrowserClients({ baseUrl: "http://127.0.0.1:" + app.port + "/rpc" });
  const local = { "X-SF-Local": "1" };
  for (const headers of [local, { Authorization: "Bearer probe" }]) {
    await assert.rejects(clients["record.v1.RecordService"].getRecord({}, { headers }), { code: Code.InvalidArgument });
    await assert.rejects(clients["record.v1.RecordService"].createRecord({}, { headers }), { code: Code.PermissionDenied });
    await assert.rejects(clients["record.v1.RecordServiceExtra"].inspect({}, { headers }), { code: Code.Unauthenticated });
  }
  for (const Authorization of ["", "Bearer wrong"]) {
    const headers = { ...local, Authorization };
    await assert.rejects(clients["record.v1.RecordService"].getRecord({}, { headers }), { code: Code.Unauthenticated });
  }
} finally {
  await app.close();
}

const service = "record.v1.RecordServiceExtra";
const methods = services[service].method;
const actor = { id: "u", permissions: ["records:read", "accounts:read"], roles: ["editor"], scopes: ["west"] };
const direct = { id: "u", roles: ["director"] };
assert.deepEqual(permissionsForRoles(["director", "reader", "director"]), ["accounts:read", "records:read"]);
assert.deepEqual(permissionsForRoles(["editor", "constructor", "toString", "missing"]), []);
assert.deepEqual(permissionsForRoles(["__proto__"]), ["special"]);
assert.deepEqual(permissionsForRoles("director"), []);
assert.deepEqual(resolvePrincipal({ id: "u", permissions: ["direct", "direct"] }).permissions, ["direct"]);
assert.deepEqual(resolvePrincipal({ ...direct, permissions: ["extra", "records:read"] }), {
  id: "u", scopes: [],
  roles: ["director", "editor", "manager", "reader"],
  permissions: ["extra", "records:read", "accounts:read"],
});
for (const unknown of ["/missing.Service/Open", "constructor", "__proto__"]) {
  assert.equal(can(unknown, actor), false);
  assert.equal(mayAccess(unknown), false);
}
assert.equal(can(methods.inspect), false);
assert.equal(mayAccess(methods.inspect), true);
assert.equal(mayAccess(methods.inspect, null), false);
assert.equal(mayAccess(methods.scoped), false);
assert.equal(mayAccess(methods.scoped, undefined, "west"), true);
assert.equal(mayAccess(methods.scoped, null, "west"), false);

// A policy-admitted call reaches the generated unimplemented handler.
// Check both browser entry points against a real Connect request.
let principal;
const server = await startServer({ port: 0, database: ":memory:", authenticate: () => principal });
try {
  const client = createBrowserClients({ baseUrl: "http://127.0.0.1:" + server.port + "/rpc" })[service];
  for (const [method, user, scope, code, reason] of [
    [methods.open, null, "", Code.Unimplemented],
    [methods.unmarked, null, "", Code.Unimplemented],
    [methods.inspect, null, "", Code.Unauthenticated],
    [methods.inspect, { ...actor, id: "" }, "", Code.Unauthenticated],
    [methods.inspect, actor, "", Code.Unimplemented],
    [methods.derived, direct, "", Code.Unimplemented],
    [methods.derived, { id: "u", roles: ["editor", "reader"], permissions: ["accounts:read"] }, "", Code.Unimplemented],
    [methods.derived, { id: "u", roles: ["reader", "editor"] }, "", Code.PermissionDenied, "PERMISSION_DENIED"],
    [methods.derived, { ...actor, roles: ["reader"] }, "", Code.PermissionDenied, "ROLE_DENIED"],
    [methods.derived, { id: "u", roles: ["unknown"] }, "", Code.PermissionDenied],
    [methods.derived, { id: "u", roles: ["director", {}] }, "", Code.PermissionDenied],
    [methods.scoped, direct, "west", Code.PermissionDenied],
    [methods.scoped, { ...direct, scopes: ["west"] }, "east", Code.PermissionDenied],
    [methods.scoped, { ...direct, scopes: ["west"] }, "west", Code.Unimplemented],
    [methods.scoped, { ...actor, permissions: ["records:read"] }, "west", Code.PermissionDenied],
    [methods.scoped, { ...actor, permissions: ["records:read", "records:read"] }, "west", Code.PermissionDenied],
    [methods.scoped, { ...actor, roles: ["viewer"] }, "west", Code.PermissionDenied],
    // A malformed identity provider must never turn substring matches into grants.
    [methods.scoped, { ...actor, permissions: "records:read accounts:read" }, "west", Code.PermissionDenied],
    [methods.scoped, { ...actor, roles: "owner" }, "west", Code.PermissionDenied],
    [methods.scoped, { ...actor, scopes: "northwest" }, "west", Code.PermissionDenied],
    [methods.scoped, actor, "", Code.PermissionDenied],
    [methods.scoped, actor, "east", Code.PermissionDenied],
    [methods.scoped, actor, "west", Code.Unimplemented],
    [methods.scoped, { ...actor, roles: ["owner"] }, "west", Code.Unimplemented],
  ]) {
    principal = user;
    const path = "/" + service + "/" + method.name;
    assert.equal(can(method, user, scope), code === Code.Unimplemented, path);
    assert.equal(mayAccess(path, user, scope), code === Code.Unimplemented, path);
    await assert.rejects(client[method.localName]({ tenantId: scope }), (error) => {
      assert.equal(error.code, code, path);
      if (reason) assert.equal(error.metadata.get("X-Error-Reason"), reason, path);
      return true;
    });
  }
} finally {
  await server.close();
}

// An inherited grant must not bypass the per-service token restriction.
const limited = await startServer({
  port: 0, database: ":memory:", token: "probe", roles: ["director"],
  credentialService: new Map([[service, ["records:read"]]]),
});
try {
  const client = createBrowserClients({ baseUrl: "http://127.0.0.1:" + limited.port + "/rpc" })[service];
  await assert.rejects(client.derived({}, { headers: { Authorization: "Bearer probe" } }), (error) => {
    assert.equal(error.code, Code.PermissionDenied);
    assert.equal(error.metadata.get("X-Error-Reason"), "PERMISSION_DENIED");
    assert.match(error.message, /accounts:read/);
    return true;
  });
} finally {
  await limited.close();
}
