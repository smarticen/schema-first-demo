import assert from "node:assert/strict";
import { test } from "node:test";
import { Code, createHandlerContext } from "@connectrpc/connect";
import { authorize, contextValues, principalKey } from "../.build/server/auth.js";
import { config } from "../.build/server/config.js";
import { services } from "../.build/src/gen/sdk.js";

const todo = services["todo.v1.TodoService"];
const local = { host: "localhost:8000", "x-sf-local": "1" };
const denied = { code: Code.Unauthenticated };

async function identify(headers, options = {}, service = todo, peer = "127.0.0.1") {
  const ctx = createHandlerContext({
    service,
    method: service.method.getTodo,
    requestHeader: headers,
    contextValues: contextValues({ headers, socket: { remoteAddress: peer } }),
  });
  try {
    await authorize(
      ctx,
      { public: false, permissions: [], roles: [] },
      {
        ...config,
        local: true,
        token: "test",
        ...options,
      },
    );
    return ctx.values.get(principalKey).id;
  } finally {
    ctx.abort();
  }
}

test("local credentials require a direct loopback request with no Authorization header", async () => {
  assert.equal(await identify({ ...local, origin: "http://localhost:8000" }), "local");
  await assert.rejects(identify(local, {}, todo, "192.0.2.1"), denied);
  for (const extra of [
    { host: "example.org" },
    { origin: "http://localhost:8001" },
    { "sec-fetch-site": "cross-site" },
    { "x-sf-local": "0" },
    { Forwarded: "" },
    { "x-forwarded-host": "localhost" },
    { "x-real-ip": "127.0.0.1" },
    { via: "proxy" },
    { authorization: "" },
    { authorization: "Bearer invalid" },
  ]) {
    await assert.rejects(identify({ ...local, ...extra }), denied);
  }
  await assert.rejects(identify({ ...local, authorization: "Bearer test" }, { token: "" }), denied);
});

test("only configured credentials are scoped to the Todo service", async () => {
  const other = { ...todo, typeName: "other.v1.TodoService" };
  const bearer = { authorization: "Bearer test" };
  assert.equal(await identify(bearer), "token");
  await assert.rejects(identify(bearer, {}, other), denied);
  await assert.rejects(identify(local, {}, other), denied);
  assert.equal(await identify(bearer, { credentialService: undefined }, other), "token");
  const authenticate = async () => ({ id: "custom", roles: [], permissions: [], scopes: [] });
  assert.equal(await identify({}, { authenticate }, other), "custom");
  await assert.rejects(identify(bearer, { authenticate: async () => undefined }), denied);
});
