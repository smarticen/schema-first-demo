import assert from "node:assert/strict";
import test from "node:test";
import { handle } from "../src/handler.ts";

for (const [method, path, status] of [
  ["GET", "/healthz", 204],
  ["GET", "/missing", 404],
  ["POST", "/healthz", 404],
]) {
  test(`${method} ${path}`, () => {
    const response = handle(new Request("https://example.test" + path, { method }));
    assert.equal(response.status, status);
  });
}
