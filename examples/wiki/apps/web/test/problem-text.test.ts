import assert from "node:assert/strict";
import test from "node:test";

import { Code, ConnectError } from "@connectrpc/connect";
import { errorContracts, rpcError } from "@client/sdk";
import { message } from "../src/app/workspace";
import { historicalDetail, problemText } from "../src/data/problemText";

test("the editor localizes contract keys and preserves specific business guidance", () => {
  for (const contract of errorContracts) {
    const error = rpcError(contract);
    assert.match(message(error), /\p{Script=Han}/u);
    error.metadata.delete("X-I18n-Key");
    assert.match(message(error), /\p{Script=Han}/u);
  }
  const conflict = new ConnectError("server text may change", Code.Aborted);
  assert.match(problemText(conflict, "blueprint"), /最新保存/);
  const invalid = new ConnectError(
    "请先移除「所属产品」的关联",
    Code.InvalidArgument,
  );
  assert.equal(problemText(invalid, "blueprint"), invalid.rawMessage);
  assert.equal(message(new Error("已保留本地副本")), "已保留本地副本");
  const failure = new ConnectError("SQL internals", Code.Internal);
  assert.doesNotMatch(problemText(failure, "refresh"), /SQL/);
});

test("old refresh records retain the cause description without transport details", () => {
  const old =
    "原稿 · error: code = 400 reason = INVALID_INPUT message = 缺少必填项「归属」 metadata = map[] cause = <nil>";
  assert.equal(historicalDetail(old), "原稿 · 缺少必填项「归属」");
  const plain = "业务上的 metadata = 兼容";
  assert.equal(historicalDetail(plain), plain);
});
