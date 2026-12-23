import assert from "node:assert/strict";
import createClient from "openapi-fetch";
import type { paths } from "./schema";

async function smoke(baseUrl: string) {
  const api = createClient<paths>({ baseUrl });
  const info = await api.GET("/v1/info");
  assert.equal(info.response.status, 200);
  assert.equal(info.data?.itemCount, 42);

  const body = { title: "Test", ownerEmail: "pilot@example.org" };
  const denied = await api.POST("/v1/items", { body });
  assert.equal(denied.response.status, 401);

  const created = await api.POST("/v1/items", {
    body,
    headers: { Authorization: "Bearer demo:operator" },
  });
  assert.equal(created.response.status, 200);
  assert.equal(created.data?.item?.ownerEmail, body.ownerEmail);
  console.log("openapi-fetch GET 200, POST 401, POST 200");
}

smoke(process.argv[2]).catch((err) => {
  console.error(err);
  process.exitCode = 1;
});
